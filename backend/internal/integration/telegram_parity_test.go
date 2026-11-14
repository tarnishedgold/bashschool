package integration

import (
	"bashkir-school/backend/internal/domain"
	"bashkir-school/backend/internal/repository/postgres"
	"bashkir-school/backend/internal/security"
	"bashkir-school/backend/internal/service"
	"bashkir-school/backend/internal/transport/telegram"
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestTelegramWebsiteParity(t *testing.T) {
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

	tokens, _ := security.New("test_only_secret_long_enough_for_hs256_signing")
	app := service.New(store, tokens, nil)
	var last map[string]any
	client := &http.Client{Transport: telegramStub(func(r *http.Request) (*http.Response, error) {
		last = map[string]any{}
		if err := json.NewDecoder(r.Body).Decode(&last); err != nil {
			t.Fatal(err)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ok":true}`))}, nil
	})}
	bot := telegram.New(app, client)
	handle := func(text string, callback bool) { bot.Handle(ctx, "fake", 987, 987, text, callback) }
	state := func() map[string]any {
		t.Helper()
		record, e := app.BotDialogue(ctx, 987)
		if e != nil {
			t.Fatal(e)
		}
		var d map[string]any
		if e = json.Unmarshal(record.Context, &d); e != nil {
			t.Fatal(e)
		}
		return d
	}
	handle("/register", false)
	handle("Ученик", false)
	handle("student-bot@example.org", false)
	bot = telegram.New(app, client) // registration resumes after restart without keeping a password
	handle("test_password_123", false)
	id, e := app.TelegramAccount(ctx, 987)
	if e != nil {
		t.Fatal("native registration failed", e, last)
	}
	if _, e = app.Login(ctx, domain.Parameters{}, service.LoginInput{Email: "student-bot@example.org", Password: "test_password_123"}); e != nil {
		t.Fatal("website login for bot user failed", e)
	}
	var school *string
	var role string
	if e = pool.QueryRow(ctx, `SELECT role,school_id FROM users WHERE id=$1`, id).Scan(&role, &school); e != nil || role != "student" || school != nil {
		t.Fatal("registration privileges", role, school, e)
	}
	handle("/daily", false)
	d := state()
	options := d["options"].([]any)
	if len(options) != 2 {
		t.Fatal(d)
	}
	nonce := d["nonce"].(string)
	var expected string
	if e = pool.QueryRow(ctx, `SELECT expected_translation FROM tasks WHERE id=$1`, d["id"]).Scan(&expected); e != nil {
		t.Fatal(e)
	}
	wrong := 0
	if options[0] == expected {
		wrong = 1
	}
	handle(fmt.Sprintf("act:%s:%d", nonce, wrong), true)
	var xp int
	if e = pool.QueryRow(ctx, `SELECT xp FROM users WHERE id=$1`, id).Scan(&xp); e != nil || xp != 0 {
		t.Fatal("wrong answer awarded XP", xp, e)
	}
	if !strings.Contains(fmt.Sprint(last["text"]), "Неправильно") || !strings.Contains(fmt.Sprint(last["text"]), expected) {
		t.Fatal("missing feedback", last)
	}
	handle(fmt.Sprintf("act:%s:%d", nonce, wrong), true)
	handle("act:"+nonce+":next", true)
	d = state()
	options = d["options"].([]any)
	if e = pool.QueryRow(ctx, `SELECT expected_translation FROM tasks WHERE id=$1`, d["id"]).Scan(&expected); e != nil {
		t.Fatal(e)
	}
	right := 0
	if options[0] != expected {
		right = 1
	}
	callback := fmt.Sprintf("act:%s:%d", d["nonce"], right)
	bot = telegram.New(app, client)
	handle(callback, true)
	if e = pool.QueryRow(ctx, `SELECT xp FROM users WHERE id=$1`, id).Scan(&xp); e != nil || xp <= 0 {
		t.Fatal("correct answer did not award XP", xp, e)
	}
	savedXP := xp
	handle(callback, true)
	_ = pool.QueryRow(ctx, `SELECT xp FROM users WHERE id=$1`, id).Scan(&xp)
	if xp != savedXP {
		t.Fatal("callback duplicated XP")
	}
	handle("/vocabulary", false)
	if !strings.Contains(fmt.Sprint(last["text"]), expected) {
		t.Fatal("dictionary missing translation", last)
	}
	handle("/review", false)
	d = state()
	if len(d["options"].([]any)) != 2 || d["session"] == "" {
		t.Fatal("review missing choices", d)
	}
	handle("/cancel", false)
	handle(fmt.Sprintf("act:%s:0", d["nonce"]), true)
	if !strings.Contains(fmt.Sprint(last["text"]), "устарела") {
		t.Fatal("old review button accepted", last)
	}
	handle("/library", false)
	d = state()
	if d["kind"] != "library" {
		t.Fatal(d)
	}
	handle("act:"+d["nonce"].(string)+":nextpage", true)
	if state()["page"] != float64(1) {
		t.Fatal("search pagination failed", state())
	}
	handle("/library несуществующееслово", false)
	if !strings.Contains(fmt.Sprint(last["text"]), "Ничего не найдено") {
		t.Fatal(last)
	}
	handle("/quests", false)
	if !strings.Contains(fmt.Sprint(last["text"]), "Задания") || !strings.Contains(fmt.Sprint(last["text"]), "Переводы") {
		t.Fatal("goals not separated", last)
	}
	handle("/profile", false)
	if !strings.Contains(fmt.Sprint(last["text"]), "Уровень:") {
		t.Fatal(last)
	}
	handle("/pairs", false)
	d = state()
	handle("act:"+d["nonce"].(string)+":0", true)
	handle("/moderation", false)
	if !strings.Contains(fmt.Sprint(last["text"]), "Нет доступа") {
		t.Fatal("student can moderate", last)
	}
	// Moderation role is read anew on every update, including old buttons.
	if _, e = pool.Exec(ctx, `UPDATE users SET role='moderator' WHERE id=$1;`, id); e != nil {
		t.Fatal(e)
	}
	if _, e = pool.Exec(ctx, `UPDATE translations SET status='expert_review';UPDATE moderation_cases SET status='open',resolved_at=NULL`); e != nil {
		t.Fatal(e)
	}
	handle("/moderation", false)
	d = state()
	if d["kind"] != "moderation" || len(d["ids"].([]any)) == 0 {
		t.Fatal("moderation choices missing", d, last)
	}
	moderationCallback := "act:" + d["nonce"].(string) + ":0"
	if _, e = pool.Exec(ctx, `UPDATE users SET role='student' WHERE id=$1`, id); e != nil {
		t.Fatal(e)
	}
	handle(moderationCallback, true)
	if !strings.Contains(fmt.Sprint(last["text"]), "Нет доступа") {
		t.Fatal("revoked moderator access retained", last)
	}
	if _, e = pool.Exec(ctx, `UPDATE users SET role='moderator' WHERE id=$1`, id); e != nil {
		t.Fatal(e)
	}
	handle(moderationCallback, true)
	if !strings.Contains(fmt.Sprint(last["text"]), "утверждён") {
		t.Fatal(last)
	}
	handle("/community", false)
	d = state()
	if d["kind"] != "community" {
		t.Fatal(d, last)
	}
	handle("act:"+d["nonce"].(string)+":0", true)
	if !strings.Contains(fmt.Sprint(last["text"]), "Голос сохранён") {
		t.Fatal(last)
	}
	// Teachers can add students by ID, but cannot choose a school themselves.
	if _, e = pool.Exec(ctx, `UPDATE users SET role='teacher',school_id=NULL WHERE id=$1`, id); e != nil {
		t.Fatal(e)
	}
	handle("/newclass Тестовый класс", false)
	if !strings.Contains(fmt.Sprint(last["text"]), "назначил") {
		t.Fatal("teacher chose school without assignment", last)
	}
	schoolResult, e := app.CreateSchool(ctx, domain.Parameters{Actor: domain.Actor{Role: "admin"}}, service.CreateSchoolInput{Name: "Школа бота"})
	if e != nil {
		t.Fatal(e)
	}
	schoolID := schoolResult.Value.(domain.Object)["id"].(string)
	_, e = app.AssignTeacherSchool(ctx, domain.Parameters{ID: id, Actor: domain.Actor{Role: "admin"}}, service.AssignTeacherSchoolInput{SchoolID: schoolID})
	if e != nil {
		t.Fatal(e)
	}
	handle("/newclass Тестовый класс", false)
	var classID string
	if e = pool.QueryRow(ctx, `SELECT id FROM classes WHERE teacher_id=$1 AND name='Тестовый класс'`, id).Scan(&classID); e != nil {
		t.Fatal(e, last)
	}
	var studentID string
	if e = pool.QueryRow(ctx, `INSERT INTO users(email,password_hash,display_name) VALUES('pupil@example.org','unused','Ученик класса') RETURNING id`).Scan(&studentID); e != nil {
		t.Fatal(e)
	}
	handle("/addstudent "+classID+" "+studentID, false)
	if !strings.Contains(fmt.Sprint(last["text"]), "добавлен") {
		t.Fatal(last)
	}
	handle("/class "+classID, false)
	if !strings.Contains(fmt.Sprint(last["text"]), "Ученик класса") {
		t.Fatal(last)
	}
	handle("/report "+classID, false)
	if !strings.Contains(fmt.Sprint(last["text"]), "Учеников: 1") {
		t.Fatal(last)
	}
	handle("/moderation", false)
	if !strings.Contains(fmt.Sprint(last["text"]), "Нет доступа") {
		t.Fatal("teacher became moderator", last)
	}

}
