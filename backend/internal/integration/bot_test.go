package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"bashkir-school/backend/internal/domain"
	"bashkir-school/backend/internal/repository/postgres"
	"bashkir-school/backend/internal/security"
	"bashkir-school/backend/internal/service"
	"bashkir-school/backend/internal/transport/telegram"

	"github.com/jackc/pgx/v5/pgxpool"
)

type telegramStub func(*http.Request) (*http.Response, error)

func (f telegramStub) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type draftTranslator struct{ source, target string }

func (d *draftTranslator) Configured() bool { return true }
func (d *draftTranslator) Model() string    { return "test-translator" }
func (d *draftTranslator) Generate(_ context.Context, _ string, source, target string) (domain.AITranslation, error) {
	d.source, d.target = source, target
	return domain.AITranslation{First: "I read a book.", Second: "I am reading a book."}, nil
}

// Opt-in integration tests create an isolated schema, never truncate user tables.
func TestBotFSMAndMigrationRestart(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("integration_%d", time.Now().UnixNano())
	if _, err = admin.Exec(ctx, `CREATE SCHEMA `+schema); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(context.Background(), `DROP SCHEMA `+schema+` CASCADE`)
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema + ",public"
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	store := postgres.New(pool)
	if err = store.Migrate(ctx, "../../../db"); err != nil {
		t.Fatal(err)
	}
	if err = store.Migrate(ctx, "../../../db"); err != nil {
		t.Fatal("restart:", err)
	}
	tokens, err := security.New("test_only_secret_long_enough_for_hs256_signing")
	if err != nil {
		t.Fatal(err)
	}
	app := service.New(store, tokens, nil)
	var count int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM candidates`).Scan(&count); err != nil || count != 64 {
		t.Fatalf("seed candidates=%d, err=%v", count, err)
	}
	var user string
	if err = pool.QueryRow(ctx, `INSERT INTO users(email,password_hash,display_name,telegram_id) VALUES('bot@example.org','test','Bot',123) RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	// The curriculum is immediately usable and exposes exactly two unlabelled choices.
	var curriculumUser string
	if err = pool.QueryRow(ctx, `INSERT INTO users(email,password_hash,display_name) VALUES('choices@example.org','test','Choices') RETURNING id`).Scan(&curriculumUser); err != nil {
		t.Fatal(err)
	}
	var starterCount int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM translations WHERE status='confirmed'`).Scan(&starterCount); err != nil || starterCount != 32 {
		t.Fatal("starter references", starterCount, err)
	}
	for _, wantCorrect := range []bool{false, true, true, false, true} {
		result, err := app.DailyTask(ctx, domain.Parameters{Actor: domain.Actor{ID: curriculumUser}, Filters: map[string]string{"langPair": "ba-ru"}})
		if err != nil {
			t.Fatal(err)
		}
		task := result.Value.(domain.Object)
		options := task["options"].([]string)
		if len(options) != 2 || options[0] == options[1] {
			t.Fatalf("two distinct options required: %#v", task)
		}
		if _, exposed := task["correctTranslation"]; exposed {
			t.Fatal("reference exposed before answer")
		}
		expected, err := store.ExpectedTranslation(ctx, task["taskId"].(string))
		if err != nil {
			t.Fatal(err)
		}
		matches := 0
		selected := ""
		for _, option := range options {
			correct := domain.NormalizeTranslation(option) == domain.NormalizeTranslation(expected)
			if correct {
				matches++
			}
			if correct == wantCorrect {
				selected = option
			}
		}
		if matches != 1 || selected == "" {
			t.Fatal("must have one correct option", options, expected)
		}
		if _, err = app.Answer(ctx, curriculumUser, task["taskId"].(string), service.AnswerInput{AnswerType: "choice", Translation: "Вариант вне задания", IdempotencyKey: security.UUID()}); err == nil {
			t.Fatal("accepted unoffered choice")
		}
		before, err := store.GetUserProgress(ctx, curriculumUser)
		if err != nil {
			t.Fatal(err)
		}
		answer, err := app.Answer(ctx, curriculumUser, task["taskId"].(string), service.AnswerInput{AnswerType: "choice", Translation: selected, IdempotencyKey: security.UUID()})
		if err != nil || answer["correct"] != wantCorrect {
			t.Fatal("choice grading", answer, err)
		}
		if !wantCorrect && (answer["xpEarned"] != 0 || answer["totalXp"] != before.XP || answer["questBonusXp"] != 0) {
			t.Fatal("wrong answer awarded XP", answer, before)
		}
		if wantCorrect && answer["baseXp"] != 10 {
			t.Fatal("correct answer missing XP", answer)
		}
	}
	// Level badges depend on accumulated XP, independently of the number of completed tasks.
	if _, err = pool.Exec(ctx, `UPDATE users SET xp=1400 WHERE id=$1`, curriculumUser); err != nil {
		t.Fatal(err)
	}
	levelProgress, err := app.Progress(ctx, domain.Parameters{Actor: domain.Actor{ID: curriculumUser}})
	if err != nil {
		t.Fatal(err)
	}
	levelValues := levelProgress.Value.(domain.Object)
	if levelValues["level"] != 5 || levelValues["xpInLevel"] != 0 || levelValues["xpForNextLevel"] != 600 {
		t.Fatal("level curve", levelValues)
	}
	badges, err := app.Achievements(ctx, domain.Parameters{Actor: domain.Actor{ID: curriculumUser}})
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, badge := range badges.Value.([]domain.Object) {
		if badge["criterion"] != "level" {
			continue
		}
		checked++
		want := badge["threshold"].(int) <= 5
		if badge["unlocked"] != want {
			t.Fatal("level badge threshold", badge)
		}
	}
	if checked != 5 {
		t.Fatal("missing level badges", checked)
	}
	// Draft generation produces proposals in the chosen direction and never approves them.
	if _, err = pool.Exec(ctx, `INSERT INTO language_pairs(code,source_lang,target_lang,name,active) VALUES('ba-en','ba','en','Башкирский → Английский',TRUE)`); err != nil {
		t.Fatal(err)
	}
	var materialID string
	if err = pool.QueryRow(ctx, `SELECT id FROM materials LIMIT 1`).Scan(&materialID); err != nil {
		t.Fatal(err)
	}
	draft, err := store.CreateFragment(ctx, materialID, "Мин китап уҡыйым.", "ba", "", nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.CreateFragment(ctx, materialID, "Я читаю книгу.", "ru", "", nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	translator := &draftTranslator{}
	draftApp := service.New(store, tokens, translator)
	generated, err := draftApp.GenerateLiteratureCandidates(ctx, domain.Parameters{ID: draft.ID, Actor: domain.Actor{ID: user, Role: "admin"}, Filters: map[string]string{"langPair": "ba-en"}})
	if err != nil || generated.Value.(domain.Object)["first"] != "I read a book." || translator.source != "ba" || translator.target != "en" {
		t.Fatal("draft generation", generated, translator, err)
	}
	drafts, err := store.ListContentDrafts(ctx, "ba-en", "")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range drafts {
		if item.SourceLang != "ba" {
			t.Fatal("draft language mismatch", item)
		}
		if item.ID == draft.ID {
			found = true
			if item.First == nil || *item.First != "I read a book." || item.Second == nil || *item.Second != "I am reading a book." || item.Status != "draft" {
				t.Fatal("proposal not persisted", item)
			}
		}
	}
	if !found {
		t.Fatal("generated proposal missing from drafts")
	}
	searched, err := store.ListContentDrafts(ctx, "ba-en", "reading")
	if err != nil || len(searched) != 1 || searched[0].ID != draft.ID {
		t.Fatal("draft search", searched, err)
	}
	emptyDrafts, err := store.ListContentDrafts(ctx, "ba-en", "несуществующее слово")
	if err != nil || len(emptyDrafts) != 0 {
		t.Fatal("draft search ignored filter", emptyDrafts, err)
	}

	var approved int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM translations WHERE fragment_id=$1`, draft.ID).Scan(&approved); err != nil || approved != 0 {
		t.Fatal("AI proposal was automatically approved", approved, err)
	}
	// Both proposals can be published; the second proposal is not a distractor.
	proposals := service.SaveManualTranslationsInput{LanguagePair: "ba-en", First: "I read a book.", Second: "I am reading a book."}
	if _, err = draftApp.SaveManualTranslations(ctx, domain.Parameters{ID: draft.ID, Actor: domain.Actor{ID: user, Role: "admin"}}, proposals); err != nil {
		t.Fatal("save proposals", err)
	}
	if _, err = draftApp.PublishLiteratureFragment(ctx, domain.Parameters{ID: draft.ID, Actor: domain.Actor{ID: user, Role: "admin"}}, service.PublishLiteratureFragmentInput{LanguagePair: "ba-en"}); err != nil {
		t.Fatal("publish without wrong variant", err)
	}
	var reviewID, referenceID string
	if err = pool.QueryRow(ctx, `SELECT mc.id,c.id FROM moderation_cases mc JOIN candidates c ON c.fragment_id=mc.fragment_id AND c.lang_pair=mc.lang_pair WHERE mc.fragment_id=$1 AND mc.lang_pair='ba-en' AND c.translation=$2`, draft.ID, proposals.First).Scan(&reviewID, &referenceID); err != nil {
		t.Fatal(err)
	}
	if _, err = draftApp.ResolveCase(ctx, domain.Parameters{ID: reviewID, Actor: domain.Actor{ID: user, Role: "admin"}}, service.ResolveCaseInput{CandidateID: referenceID}); err != nil {
		t.Fatal(err)
	}
	if _, err = draftApp.Daily(ctx, curriculumUser, "ba-en"); err != service.ErrNotFound {
		t.Fatal("single approved item cannot provide distractor", err)
	}
	var englishBank string
	if err = pool.QueryRow(ctx, `INSERT INTO fragments(material_id,text_ba,source_lang,review_status) VALUES($1,'Һаумыһығыҙ!','ba','published') RETURNING id`, materialID).Scan(&englishBank); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO candidates(fragment_id,lang_pair,translation,is_seed) VALUES($1,'ba-en','Hello!',TRUE)`, englishBank); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO translations(fragment_id,lang_pair,translation,status) VALUES($1,'ba-en','Hello!','confirmed')`, englishBank); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO tasks(user_id,fragment_id,candidate_id,lang_pair,status) SELECT $1,$2,id,'ba-en','completed' FROM candidates WHERE fragment_id=$2`, curriculumUser, englishBank); err != nil {
		t.Fatal(err)
	}
	englishTask, err := draftApp.Daily(ctx, curriculumUser, "ba-en")
	if err != nil || englishTask.FragmentID != draft.ID {
		t.Fatal("approved proposal exercise", englishTask, err)
	}
	choices, err := store.ExerciseOptions(ctx, englishTask.ID)
	if err != nil {
		t.Fatal(err)
	}
	expectedChoices := map[string]bool{proposals.First: true, "Hello!": true}
	if len(choices) != 2 || !expectedChoices[choices[0]] || !expectedChoices[choices[1]] {
		t.Fatal("distractor must come from approved bank", choices)
	}
	client := &http.Client{Transport: telegramStub(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ok":true}`))}, nil
	})}
	bot := telegram.New(app, client)
	bot.Handle(ctx, "test-token", 123, 123, "/daily", false)
	state, task, err := app.BotSession(ctx, 123)
	if err != nil || state != "waiting_answer" || task == nil {
		t.Fatalf("daily state=%s task=%v error=%v", state, task, err)
	}
	// Old buttons must not act on a newly assigned task.
	bot.Handle(ctx, "test-token", 123, 123, "confirm:00000000-0000-4000-a000-000000000000", true)
	state, _, _ = app.BotSession(ctx, 123)
	if state != "waiting_answer" {
		t.Fatal("stale button changed state")
	}
	record, err := app.BotDialogue(ctx, 123)
	if err != nil {
		t.Fatal(err)
	}
	var dialogue struct {
		Nonce   string
		Options []string
	}
	if err = json.Unmarshal(record.Context, &dialogue); err != nil {
		t.Fatal(err)
	}
	// A fresh transport instance resumes persisted choices after a restart.
	bot = telegram.New(app, client)
	bot.Handle(ctx, "test-token", 123, 123, "act:"+dialogue.Nonce+":0", true)
	state, _, _ = app.BotSession(ctx, 123)
	if state != "result" {
		t.Fatal("choice result was not persisted", state)
	}
	var answers int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM answers WHERE task_id=$1`, *task).Scan(&answers); err != nil || answers != 1 {
		t.Fatal("choice not saved", answers, err)
	}
	bot.Handle(ctx, "test-token", 123, 123, "act:"+dialogue.Nonce+":0", true)
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM answers WHERE task_id=$1`, *task).Scan(&answers); err != nil || answers != 1 {
		t.Fatal("duplicate callback created an answer", answers, err)
	}
	bot.Handle(ctx, "test-token", 123, 123, "/cancel", false)
	state, task, err = app.BotSession(ctx, 123)
	if err != nil || state != "idle" || task != nil {
		t.Fatal("cancel did not reset persisted state")
	}
	bot.Handle(ctx, "test-token", 123, 123, "/start", false)
}
