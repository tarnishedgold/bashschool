package integration

import (
	"bashkir-school/backend/internal/domain"
	"bashkir-school/backend/internal/repository/postgres"
	"bashkir-school/backend/internal/security"
	"bashkir-school/backend/internal/service"
	"context"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"testing"
	"time"
)

func TestCommunityLearningVocabularyAndSchoolPermissions(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL for PostgreSQL integration tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("learning_%d", time.Now().UnixNano())
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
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
		t.Fatal("migration restart:", err)
	}
	// Keep this scenario about unresolved community submissions; the curriculum is tested separately.
	if _, err = pool.Exec(ctx, `UPDATE translations SET status='expert_review'; UPDATE moderation_cases SET status='open',resolved_at=NULL`); err != nil {
		t.Fatal(err)
	}
	tokens, _ := security.New("test_only_secret_long_enough_for_hs256_signing")
	app := service.New(store, tokens, nil)
	createUser := func(n int, role string) string {
		t.Helper()
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO users(email,password_hash,display_name,role) VALUES($1,'test',$1,$2) RETURNING id`, fmt.Sprintf("learning%d@example.org", n), role).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	users := []string{}
	for i := 0; i < 5; i++ {
		users = append(users, createUser(i, "student"))
	}
	learner := createUser(10, "student")
	if _, err = app.Daily(ctx, learner, "ba-ru"); err != service.ErrNotFound {
		t.Fatalf("unapproved task exposed: %v", err)
	}
	var fragment, reference, wrong string
	err = pool.QueryRow(ctx, `SELECT f.id,c.translation,w.translation FROM fragments f JOIN candidates c ON c.fragment_id=f.id AND c.is_correct=TRUE JOIN candidates w ON w.fragment_id=f.id AND w.is_correct=FALSE ORDER BY f.id LIMIT 1`).Scan(&fragment, &reference, &wrong)
	if err != nil {
		t.Fatal(err)
	}
	// A second approved fragment supplies bank distractors; these users have already seen it.
	var bankFragment, bankCandidate, bankText string
	if err = pool.QueryRow(ctx, `SELECT c.fragment_id,c.id,c.translation FROM candidates c WHERE c.fragment_id<>$1 AND c.is_correct=TRUE AND NOT EXISTS(SELECT 1 FROM candidates current WHERE current.fragment_id=$1 AND normalize_translation(current.translation)=normalize_translation(c.translation)) LIMIT 1`, fragment).Scan(&bankFragment, &bankCandidate, &bankText); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `UPDATE translations SET status='confirmed',translation=$2 WHERE fragment_id=$1;`, bankFragment, bankText); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `UPDATE moderation_cases SET status='consensus' WHERE fragment_id=$1`, bankFragment); err != nil {
		t.Fatal(err)
	}
	for _, id := range append(append([]string{}, users...), learner) {
		if _, err = pool.Exec(ctx, `INSERT INTO tasks(user_id,fragment_id,candidate_id,lang_pair,status,expected_translation) VALUES($1,$2,$3,'ba-ru','completed',$4)`, id, bankFragment, bankCandidate, bankText); err != nil {
			t.Fatal(err)
		}
	}
	// A legacy retired task must not permanently hide a subsequently approved fragment.
	if _, err = pool.Exec(ctx, `INSERT INTO tasks(user_id,fragment_id,candidate_id,lang_pair,status) SELECT $1,$2,id,'ba-ru','retired' FROM candidates WHERE fragment_id=$2 LIMIT 1`, learner, fragment); err != nil {
		t.Fatal(err)
	}
	for i, user := range users {
		_, err = app.VoteTranslation(ctx, domain.Parameters{ID: fragment, Actor: domain.Actor{ID: user, Role: "student"}}, service.VoteInput{Translation: reference, LanguagePair: "ba-ru"})
		if err != nil {
			t.Fatal(err)
		}
		if i < 4 {
			if _, err = app.Daily(ctx, learner, "ba-ru"); err != service.ErrNotFound {
				t.Fatal("approved before five voters", err)
			}
		}
	}
	task, err := app.Daily(ctx, learner, "ba-ru")
	if err != nil {
		t.Fatal(err)
	}
	if task.FragmentID != fragment {
		t.Fatal("wrong approved fragment")
	}
	options, err := store.ExerciseOptions(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, option := range options {
		if option != reference {
			wrong = option
		}
	}
	if wrong != bankText {
		t.Fatal("distractor not taken from approved bank", options, bankText)
	}
	key := security.UUID()
	result, err := app.Answer(ctx, learner, task.ID, service.AnswerInput{AnswerType: "choice", Translation: wrong, IdempotencyKey: key})
	if err != nil {
		t.Fatal(err)
	}
	if result["correct"] != false || result["correctTranslation"] != reference || result["xpEarned"] != 0 {
		t.Fatalf("wrong grading: %#v", result)
	}
	repeated, err := app.Answer(ctx, learner, task.ID, service.AnswerInput{AnswerType: "choice", Translation: wrong, IdempotencyKey: key})
	if err != nil || repeated["correct"] != false || repeated["alreadyProcessed"] != true {
		t.Fatalf("receipt: %#v %v", repeated, err)
	}
	var votes int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM translation_votes WHERE fragment_id=$1`, fragment).Scan(&votes); err != nil || votes != 5 {
		t.Fatal("exercises changed consensus", votes, err)
	}
	entries, err := store.ListVocabulary(ctx, learner, "ba-ru")
	if err != nil || len(entries) != 1 || entries[0].Translation != reference {
		t.Fatalf("vocabulary: %#v %v", entries, err)
	}

	practiceParameters := domain.Parameters{ID: fragment, Actor: domain.Actor{ID: learner}}
	newPractice := func() string {
		t.Helper()
		card, err := app.VocabularyPractice(ctx, practiceParameters)
		if err != nil {
			t.Fatal(err)
		}
		options := card.Value.(domain.Object)["options"].([]string)
		if len(options) != 2 {
			t.Fatal("repeat requires two options")
		}
		return card.Value.(domain.Object)["sessionId"].(string)
	}
	wrongSession := newPractice()
	wrongReview, err := app.RepeatVocabulary(ctx, practiceParameters, service.ReviewInput{SessionID: wrongSession, Translation: wrong, LanguagePair: "ba-ru"})
	if err != nil || wrongReview.Value.(domain.Object)["xpEarned"] != 0 || wrongReview.Value.(domain.Object)["correct"] != false {
		t.Fatal("wrong repeat awarded XP", wrongReview, err)
	}
	session := newPractice()
	review, err := app.RepeatVocabulary(ctx, practiceParameters, service.ReviewInput{SessionID: session, Translation: reference, LanguagePair: "ba-ru"})
	if err != nil || review.Value.(domain.Object)["correct"] != true || review.Value.(domain.Object)["xpEarned"] != 10 {
		t.Fatal("repeat", review, err)
	}
	replay, err := app.RepeatVocabulary(ctx, practiceParameters, service.ReviewInput{SessionID: session, Translation: reference, LanguagePair: "ba-ru"})
	if err != nil || replay.Value.(domain.Object)["alreadyProcessed"] != true {
		t.Fatal("repeat replay", replay, err)
	}
	current, err := store.GetUserProgress(ctx, learner)
	if err != nil || current.XP != 10 {
		t.Fatal("duplicate reward", current, err)
	}
	_, err = app.RepeatVocabulary(ctx, domain.Parameters{ID: fragment, Actor: domain.Actor{ID: users[0]}}, service.ReviewInput{SessionID: session, Translation: reference, LanguagePair: "ba-ru"})
	if err == nil {
		t.Fatal("other user's vocabulary accessible")
	}
	quests, err := app.DailyQuests(ctx, domain.Parameters{Actor: domain.Actor{ID: learner}})
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range quests.Value.(domain.Object)["quests"].([]domain.Object) {
		if q["category"] == "translations" && q["progress"] != 0 {
			t.Fatal("exercise counted as vote", q)
		}
		if q["code"] == "three_exercises" && q["progress"] != 0 {
			t.Fatal("missing exercise progress", q)
		}
	}
	// A different learner fixes the wrong translation and receives a positive verdict.
	otherTask, err := app.Daily(ctx, users[0], "ba-ru")
	if err != nil {
		t.Fatal(err)
	}
	result, err = app.Answer(ctx, users[0], otherTask.ID, service.AnswerInput{AnswerType: "correction", Translation: reference, IdempotencyKey: security.UUID()})
	if err != nil || result["correct"] != true {
		t.Fatal("correct answer rejected", result, err)
	}
	// Moderator approval works without waiting for a community threshold.
	moderator := createUser(30, "moderator")
	var caseID, candidateID, nextFragment string
	if err = pool.QueryRow(ctx, `SELECT mc.id,c.id,c.fragment_id FROM moderation_cases mc JOIN candidates c ON c.fragment_id=mc.fragment_id AND c.lang_pair=mc.lang_pair AND c.is_correct=TRUE WHERE mc.status='open' AND mc.fragment_id<>$1 LIMIT 1`, fragment).Scan(&caseID, &candidateID, &nextFragment); err != nil {
		t.Fatal(err)
	}
	if _, err = app.ResolveCase(ctx, domain.Parameters{ID: caseID, Actor: domain.Actor{ID: moderator, Role: "moderator"}}, service.ResolveCaseInput{CandidateID: candidateID}); err != nil {
		t.Fatal(err)
	}
	nextTask, err := app.Daily(ctx, learner, "ba-ru")
	if err != nil || nextTask.FragmentID != nextFragment {
		t.Fatal("moderator-approved translation not available", nextTask, err)
	}
	// A genuinely new community suggestion advances only translation goals.
	var freshFragment string
	if err = pool.QueryRow(ctx, `SELECT id FROM fragments f WHERE id<>$1 AND id<>$2 AND NOT EXISTS(SELECT 1 FROM translations tr WHERE tr.fragment_id=f.id AND tr.status='confirmed') LIMIT 1`, fragment, nextFragment).Scan(&freshFragment); err != nil {
		t.Fatal(err)
	}
	if _, err = app.VoteTranslation(ctx, domain.Parameters{ID: freshFragment, Actor: domain.Actor{ID: users[1], Role: "student"}}, service.VoteInput{LanguagePair: "ba-ru", Translation: "Новый вариант для проверки"}); err != nil {
		t.Fatal(err)
	}
	proposalQuests, err := app.DailyQuests(ctx, domain.Parameters{Actor: domain.Actor{ID: users[1]}})
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range proposalQuests.Value.(domain.Object)["quests"].([]domain.Object) {
		if q["code"] == "one_correction" && q["rewarded"] != true {
			t.Fatal("proposal goal not rewarded", q)
		}
		if q["category"] == "exercises" && q["progress"] != 0 {
			t.Fatal("vote counted as exercise", q)
		}
	}

	var school string
	if err = pool.QueryRow(ctx, `SELECT id FROM schools LIMIT 1`).Scan(&school); err != nil {
		t.Fatal(err)
	}
	_, err = app.UpdateMe(ctx, domain.Parameters{Actor: domain.Actor{ID: learner, Role: "student"}}, service.UpdateMeInput{SchoolID: &school})
	if err == nil {
		t.Fatal("student self-assigned school")
	}
	teacher := createUser(20, "teacher")
	administratorID := createUser(40, "admin")
	if _, err = app.CreateClass(ctx, domain.Parameters{Actor: domain.Actor{ID: teacher, Role: "teacher"}}, service.CreateClassInput{SchoolID: school, Name: "Unassigned"}); err == nil {
		t.Fatal("unassigned teacher selected own school")
	}
	if _, err = app.UpdateMe(ctx, domain.Parameters{Actor: domain.Actor{ID: teacher, Role: "teacher"}}, service.UpdateMeInput{SchoolID: &school}); err == nil {
		t.Fatal("teacher self-assigned school")
	}
	if _, err = app.AssignTeacherSchool(ctx, domain.Parameters{ID: teacher, Actor: domain.Actor{ID: teacher, Role: "teacher"}}, service.AssignTeacherSchoolInput{SchoolID: school}); err == nil {
		t.Fatal("teacher used administrator assignment")
	}
	if _, err = app.AssignTeacherSchool(ctx, domain.Parameters{ID: teacher, Actor: domain.Actor{ID: administratorID, Role: "admin"}}, service.AssignTeacherSchoolInput{SchoolID: school}); err != nil {
		t.Fatal(err)
	}
	var otherSchool string
	if err = pool.QueryRow(ctx, `SELECT id FROM schools WHERE id<>$1 LIMIT 1`, school).Scan(&otherSchool); err != nil {
		t.Fatal(err)
	}
	if _, err = app.CreateClass(ctx, domain.Parameters{Actor: domain.Actor{ID: teacher, Role: "teacher"}}, service.CreateClassInput{SchoolID: otherSchool, Name: "Wrong school"}); err == nil {
		t.Fatal("teacher created class in another school")
	}
	created, err := app.CreateClass(ctx, domain.Parameters{Actor: domain.Actor{ID: teacher, Role: "teacher"}}, service.CreateClassInput{SchoolID: school, Name: "Test class"})
	if err != nil {
		t.Fatal(err)
	}
	class := created.Value.(domain.Object)["id"].(string)
	_, err = app.AddStudent(ctx, domain.Parameters{ID: class, Actor: domain.Actor{ID: learner, Role: "student"}}, service.AddStudentInput{StudentID: learner})
	if err == nil {
		t.Fatal("student self-assigned class")
	}
	_, err = app.AddStudent(ctx, domain.Parameters{ID: class, Actor: domain.Actor{ID: teacher, Role: "teacher"}}, service.AddStudentInput{StudentID: learner})
	if err != nil {
		t.Fatal(err)
	}
	var assigned string
	if err = pool.QueryRow(ctx, `SELECT school_id FROM users WHERE id=$1`, learner).Scan(&assigned); err != nil || assigned != school {
		t.Fatal("class did not assign school", assigned, err)
	}
	// Both staff roles can add their own proposed text and resolve a disputed translation.
	for _, staff := range []domain.Actor{{ID: moderator, Role: "moderator"}, {ID: administratorID, Role: "admin"}} {
		text := "Проверенный вариант " + staff.Role
		added, err := app.AddCandidate(ctx, domain.Parameters{ID: freshFragment, Actor: staff}, service.AddCandidateInput{Translation: text, LanguagePair: "ba-ru"})
		if err != nil {
			t.Fatal("staff proposal", staff.Role, err)
		}
		candidate := added.Value.(domain.Object)["id"].(string)
		var dispute string
		if err = pool.QueryRow(ctx, `SELECT id FROM moderation_cases WHERE fragment_id=$1 AND lang_pair='ba-ru' AND status='open'`, freshFragment).Scan(&dispute); err != nil {
			t.Fatal("missing open case", err)
		}
		if _, err = app.ResolveCase(ctx, domain.Parameters{ID: dispute, Actor: domain.Actor{ID: learner, Role: "student"}}, service.ResolveCaseInput{CandidateID: candidate}); err == nil {
			t.Fatal("student resolved dispute")
		}
		if _, err = app.ResolveCase(ctx, domain.Parameters{ID: dispute, Actor: staff}, service.ResolveCaseInput{CandidateID: candidate}); err != nil {
			t.Fatal("staff resolution", staff.Role, err)
		}
		var approved string
		if err = pool.QueryRow(ctx, `SELECT translation FROM translations WHERE fragment_id=$1 AND lang_pair='ba-ru' AND status='confirmed' AND expert_confirmed`, freshFragment).Scan(&approved); err != nil || approved != text {
			t.Fatal("staff decision not saved", staff.Role, approved, err)
		}
	}

	// Three votes for one wording and two for a synonym only confirm after staff approval of equivalence.
	var synonymFragment, material string
	if err = pool.QueryRow(ctx, `SELECT id FROM materials LIMIT 1`).Scan(&material); err != nil {
		t.Fatal(err)
	}
	if err = pool.QueryRow(ctx, `INSERT INTO fragments(material_id,text_ba,source_lang,review_status) VALUES($1,'Рәхмәт һеҙгә.','ba','published') RETURNING id`, material).Scan(&synonymFragment); err != nil {
		t.Fatal(err)
	}
	firstText, secondText := "Спасибо вам.", "Благодарю вас."
	if _, err = pool.Exec(ctx, `INSERT INTO candidates(fragment_id,lang_pair,translation,is_seed) VALUES($1,'ba-ru',$2,TRUE),($1,'ba-ru',$3,TRUE)`, synonymFragment, firstText, secondText); err != nil {
		t.Fatal(err)
	}
	for i, id := range users {
		wording := firstText
		if i >= 3 {
			wording = secondText
		}
		if _, err = app.VoteTranslation(ctx, domain.Parameters{ID: synonymFragment, Actor: domain.Actor{ID: id, Role: "student"}}, service.VoteInput{LanguagePair: "ba-ru", Translation: wording}); err != nil {
			t.Fatal(err)
		}
	}
	var firstID, secondID string
	if err = pool.QueryRow(ctx, `SELECT id FROM candidates WHERE fragment_id=$1 AND translation=$2`, synonymFragment, firstText).Scan(&firstID); err != nil {
		t.Fatal(err)
	}
	if err = pool.QueryRow(ctx, `SELECT id FROM candidates WHERE fragment_id=$1 AND translation=$2`, synonymFragment, secondText).Scan(&secondID); err != nil {
		t.Fatal(err)
	}
	var status string
	if err = pool.QueryRow(ctx, `SELECT status FROM translations WHERE fragment_id=$1`, synonymFragment).Scan(&status); err != nil || status != "expert_review" {
		t.Fatal("3/2 votes should be disputed", status, err)
	}
	merge := service.MergeCandidatesInput{CandidateID: secondID, CanonicalID: firstID}
	if _, err = app.MergeCandidates(ctx, domain.Parameters{ID: synonymFragment, Actor: domain.Actor{ID: learner, Role: "student"}}, merge); err == nil {
		t.Fatal("student approved synonyms")
	}
	if _, err = app.MergeCandidates(ctx, domain.Parameters{ID: synonymFragment, Actor: domain.Actor{ID: moderator, Role: "moderator"}}, merge); err != nil {
		t.Fatal("merge synonyms", err)
	}
	var total int
	if err = pool.QueryRow(ctx, `SELECT status,confirmed FROM translations WHERE fragment_id=$1`, synonymFragment).Scan(&status, &total); err != nil || status != "confirmed" || total != 5 {
		t.Fatal("synonym votes were not combined", status, total, err)
	}
	// A moderator may choose an alias as the expert display text; counts must still use the whole group.
	added, err := app.AddCandidate(ctx, domain.Parameters{ID: synonymFragment, Actor: domain.Actor{ID: moderator, Role: "moderator"}}, service.AddCandidateInput{Translation: secondText, LanguagePair: "ba-ru"})
	if err != nil {
		t.Fatal(err)
	}
	var synonymCase string
	if err = pool.QueryRow(ctx, `SELECT id FROM moderation_cases WHERE fragment_id=$1`, synonymFragment).Scan(&synonymCase); err != nil {
		t.Fatal(err)
	}
	if _, err = app.ResolveCase(ctx, domain.Parameters{ID: synonymCase, Actor: domain.Actor{ID: moderator, Role: "moderator"}}, service.ResolveCaseInput{CandidateID: added.Value.(domain.Object)["id"].(string)}); err != nil {
		t.Fatal("expert alias", err)
	}
	third, err := app.AddCandidate(ctx, domain.Parameters{ID: synonymFragment, Actor: domain.Actor{ID: moderator, Role: "moderator"}}, service.AddCandidateInput{Translation: "Премного благодарен.", LanguagePair: "ba-ru"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = app.MergeCandidates(ctx, domain.Parameters{ID: synonymFragment, Actor: domain.Actor{ID: moderator, Role: "moderator"}}, service.MergeCandidatesInput{CandidateID: third.Value.(domain.Object)["id"].(string), CanonicalID: firstID}); err != nil {
		t.Fatal(err)
	}
	if err = pool.QueryRow(ctx, `SELECT confirmed FROM translations WHERE fragment_id=$1`, synonymFragment).Scan(&total); err != nil || total != 5 {
		t.Fatal("expert alias lost votes", total, err)
	}
	entriesFound, err := store.ListConfirmedTranslations(ctx, "ba-ru", "Спасибо вам")
	if err != nil {
		t.Fatal(err)
	}
	foundSynonym := false
	for _, entry := range entriesFound {
		if entry.FragmentID == synonymFragment {
			foundSynonym = true
			if len(entry.Synonyms) < 2 {
				t.Fatal("synonyms missing from library", entry)
			}
		}
	}
	if !foundSynonym {
		t.Fatal("search did not match synonym")
	}
	tester := createUser(60, "student")
	if _, err = pool.Exec(ctx, `INSERT INTO tasks(user_id,fragment_id,candidate_id,lang_pair,status) SELECT $1,tr.fragment_id,c.id,tr.lang_pair,'completed' FROM translations tr JOIN LATERAL(SELECT id FROM candidates WHERE fragment_id=tr.fragment_id AND lang_pair=tr.lang_pair LIMIT 1)c ON TRUE WHERE tr.status='confirmed' AND tr.fragment_id<>$2`, tester, synonymFragment); err != nil {
		t.Fatal(err)
	}
	synonymTask, err := app.Daily(ctx, tester, "ba-ru")
	if err != nil || synonymTask.FragmentID != synonymFragment {
		t.Fatal("synonym exercise", synonymTask, err)
	}
	choice, err := store.ExerciseOptions(ctx, synonymTask.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, option := range choice {
		if option != secondText {
			equal, err := store.TranslationsEquivalent(ctx, synonymFragment, "ba-ru", option, secondText)
			if err != nil || equal {
				t.Fatal("synonym used as a distractor", choice, err)
			}
		}
	}
	graded, err := app.Answer(ctx, tester, synonymTask.ID, service.AnswerInput{AnswerType: "correction", Translation: firstText, IdempotencyKey: security.UUID()})
	if err != nil || graded["correct"] != true {
		t.Fatal("synonym not accepted", graded, err)
	}
	// The same contextual equivalence works in vocabulary grading.
	sessionResult, err := app.VocabularyPractice(ctx, domain.Parameters{ID: synonymFragment, Actor: domain.Actor{ID: tester}})
	if err != nil {
		t.Fatal(err)
	}
	sessionID := sessionResult.Value.(domain.Object)["sessionId"].(string)
	if _, err = pool.Exec(ctx, `UPDATE vocabulary_practice SET answer_options=jsonb_build_array($2::text,'Другой ответ') WHERE id=$1`, sessionID, firstText); err != nil {
		t.Fatal(err)
	}
	repeatedSynonym, err := app.RepeatVocabulary(ctx, domain.Parameters{ID: synonymFragment, Actor: domain.Actor{ID: tester}}, service.ReviewInput{SessionID: sessionID, LanguagePair: "ba-ru", Translation: firstText})
	if err != nil || repeatedSynonym.Value.(domain.Object)["correct"] != true {
		t.Fatal("vocabulary synonym not accepted", repeatedSynonym, err)
	}

}
