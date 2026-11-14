package telegram

import (
	"bashkir-school/backend/internal/domain"
	"bashkir-school/backend/internal/security"
	"bashkir-school/backend/internal/service"
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

func objects(v any) []domain.Object {
	raw, _ := json.Marshal(v)
	var out []domain.Object
	_ = json.Unmarshal(raw, &out)
	return out
}
func (b *Bot) page(ctx context.Context, token string, tg, chat, edit int64, d dialogue, lines []string) {
	const size = 6
	pages := (len(lines) + size - 1) / size
	if pages == 0 {
		pages = 1
	}
	if d.Page < 0 {
		d.Page = 0
	}
	if d.Page >= pages {
		d.Page = pages - 1
	}
	d.Nonce = security.UUID()
	d.Lines = lines
	if err := b.save(ctx, tg, "list", d); err != nil {
		b.fail(token, chat, err)
		return
	}
	text := d.Text + fmt.Sprintf("\nСтраница %d/%d\n", d.Page+1, pages)
	start := d.Page * size
	end := start + size
	if end > len(lines) {
		end = len(lines)
	}
	if len(lines) == 0 {
		text += "\nНичего не найдено."
	} else {
		text += "\n" + strings.Join(lines[start:end], "\n\n")
	}
	keys := keyboard{}
	nav := []button{}
	if d.Page > 0 {
		nav = append(nav, btn("Назад", "act:"+d.Nonce+":prevpage"))
	}
	if end < len(lines) {
		nav = append(nav, btn("Далее", "act:"+d.Nonce+":nextpage"))
	}
	if len(nav) > 0 {
		keys = append(keys, nav)
	}
	if d.Kind == "vocabulary" {
		keys = append(keys, []button{btn("Повторить слова", "go:review")})
	}
	keys = append(keys, []button{btn("Меню", "go:start")})
	b.send(token, chat, edit, text, keys)
}
func (b *Bot) vocabulary(ctx context.Context, token string, tg, chat, edit int64, p domain.Parameters, arg string) {
	b.vocabularyPage(ctx, token, tg, chat, edit, p, arg, 0)
}
func (b *Bot) vocabularyPage(ctx context.Context, token string, tg, chat, edit int64, p domain.Parameters, arg string, page int) {
	result, err := b.app.Vocabulary(ctx, p)
	if err != nil {
		b.fail(token, chat, err)
		return
	}
	lines := []string{}
	q := strings.ToLower(arg)
	for _, item := range result.Value.([]service.VocabularyItem) {
		if q == "" || strings.Contains(strings.ToLower(item.SourceText+" "+item.Translation), q) {
			lines = append(lines, item.SourceText+" — "+item.Translation)
		}
	}
	b.page(ctx, token, tg, chat, edit, dialogue{Kind: "vocabulary", Pair: p.Filter("langPair", "ba-ru"), Query: arg, Page: page, Text: "Словарь\nПоиск: /vocabulary слово"}, lines)
}
func (b *Bot) library(ctx context.Context, token string, tg, chat, edit int64, p domain.Parameters, arg string) {
	b.libraryPage(ctx, token, tg, chat, edit, p, arg, 0)
}
func (b *Bot) libraryPage(ctx context.Context, token string, tg, chat, edit int64, p domain.Parameters, arg string, page int) {
	p.Filters["q"] = arg
	result, err := b.app.Translations(ctx, p)
	if err != nil {
		b.fail(token, chat, err)
		return
	}
	lines := []string{}
	for _, v := range objects(result.Value) {
		text := fmt.Sprintf("%v — %v", v["textBa"], v["translation"])
		if synonyms, ok := v["synonyms"].([]any); ok && len(synonyms) > 0 {
			text += "\nСинонимы: "
			for i, s := range synonyms {
				if i > 0 {
					text += ", "
				}
				text += fmt.Sprint(s)
			}
		}
		lines = append(lines, text)
	}
	b.page(ctx, token, tg, chat, edit, dialogue{Kind: "library", Pair: p.Filter("langPair", "ba-ru"), Query: arg, Page: page, Text: "Библиотека переводов\nПоиск: /library слово"}, lines)
}
func (b *Bot) staffCommand(ctx context.Context, token string, tg, chat, edit int64, p domain.Parameters, command, arg string) bool {
	role := p.Actor.Role
	isTeacher := role == "teacher" || role == "admin"
	teacherCommand := command == "/classes" || command == "/class" || command == "/addstudent" || command == "/newclass" || command == "/report"
	modCommand := command == "/moderation" || command == "/synonyms"
	adminCommand := command == "/drafts" || command == "/school" || command == "/schools" || command == "/role"
	if !teacherCommand && !modCommand && !adminCommand {
		return false
	}
	if teacherCommand && !isTeacher || modCommand && !staff(p) || adminCommand && role != "admin" {
		b.send(token, chat, 0, "Нет доступа к этому разделу.", nil)
		return true
	}
	var result domain.Result
	var err error
	switch command {
	case "/classes":
		result, err = b.app.MyClasses(ctx, p)
		if err == nil {
			lines := []string{}
			for _, x := range objects(result.Value) {
				lines = append(lines, fmt.Sprintf("%v · %v\nID: %v\n/class %v\n/report %v", x["name"], x["school"], x["id"], x["id"], x["id"]))
			}
			b.page(ctx, token, tg, chat, edit, dialogue{Kind: "classes", Text: "Мои классы\n/addstudent ID_класса ID_ученика\n/newclass название"}, lines)
		}
	case "/newclass":
		if arg == "" {
			b.send(token, chat, 0, "/newclass название\nАдминистратор: /newclass ID_школы название", nil)
			return true
		}
		in := service.CreateClassInput{Name: arg}
		if role == "admin" {
			in.SchoolID, in.Name, _ = strings.Cut(arg, " ")
		}
		result, err = b.app.CreateClass(ctx, p, in)
		if err == nil {
			b.send(token, chat, edit, fmt.Sprintf("Класс создан. ID: %v", result.Value.(domain.Object)["id"]), nil)
		}
	case "/addstudent":
		args := strings.Fields(arg)
		if len(args) != 2 {
			b.send(token, chat, 0, "/addstudent ID_класса ID_ученика", nil)
			return true
		}
		p.ID = args[0]
		_, err = b.app.AddStudent(ctx, p, service.AddStudentInput{StudentID: args[1]})
		if err == nil {
			b.send(token, chat, edit, "Ученик добавлен в класс.", nil)
		}
	case "/class":
		p.ID = arg
		result, err = b.app.ClassStudents(ctx, p)
		if err == nil {
			lines := []string{}
			for _, x := range objects(result.Value) {
				lines = append(lines, fmt.Sprintf("%v\nID: %v\nОпыт: %v · Заданий: %v · Серия: %v", x["displayName"], x["userId"], x["totalXp"], x["completedTasks"], x["currentStreak"]))
			}
			b.page(ctx, token, tg, chat, edit, dialogue{Kind: "class", ID: arg, Text: "Ученики класса"}, lines)
		}
	case "/report":
		p.ID = arg
		result, err = b.app.ClassStatistics(ctx, p)
		if err == nil {
			v := result.Value.(domain.Object)
			b.send(token, chat, edit, fmt.Sprintf("Отчёт по классу\nУчеников: %v\nАктивных: %v\nВыполнено заданий: %v\nСредний опыт: %v", v["studentsCount"], v["activeStudents"], v["totalCompletedTasks"], v["averageXp"]), nil)
		}
	case "/moderation":
		result, err = b.app.Cases(ctx, p)
		if err != nil {
			break
		}
		var item domain.Object
		for _, x := range objects(result.Value) {
			if x["status"] == "open" {
				item = x
				break
			}
		}
		if item == nil {
			b.send(token, chat, edit, "Открытых споров нет.", menu())
			return true
		}
		p.ID = fmt.Sprint(item["fragmentId"])
		p.Filters["langPair"] = fmt.Sprint(item["langPair"])
		result, err = b.app.FragmentCandidates(ctx, p)
		if err != nil {
			break
		}
		d := dialogue{Nonce: security.UUID(), Kind: "moderation", ID: fmt.Sprint(item["id"]), Pair: p.Filters["langPair"], Text: fmt.Sprintf("Выберите перевод для утверждения:\n%v\n\n/synonyms %v", item["textBa"], p.ID)}
		for _, x := range objects(result.Value) {
			d.Options = append(d.Options, fmt.Sprint(x["translation"]))
			d.IDs = append(d.IDs, fmt.Sprint(x["id"]))
		}
		b.card(ctx, token, tg, chat, edit, "moderation", d)
	case "/synonyms":
		p.ID = arg
		result, err = b.app.FragmentCandidates(ctx, p)
		if err != nil {
			break
		}
		d := dialogue{Nonce: security.UUID(), Kind: "synonyms", ID: arg, Pair: p.Filter("langPair", "ba-ru"), Text: "Основной вариант"}
		for _, x := range objects(result.Value) {
			if x["canonicalId"] == nil {
				d.Options = append(d.Options, fmt.Sprint(x["translation"]))
				d.IDs = append(d.IDs, fmt.Sprint(x["id"]))
			}
		}
		b.card(ctx, token, tg, chat, edit, "synonym_target", d)
	case "/drafts":
		p.Filters["q"] = arg
		result, err = b.app.LiteratureDrafts(ctx, p)
		if err != nil {
			break
		}
		items := objects(result.Value)
		if len(items) == 0 {
			b.send(token, chat, edit, "Черновики не найдены.", menu())
			return true
		}
		d := dialogue{Nonce: security.UUID(), Kind: "drafts", Pair: p.Filter("langPair", "ba-ru"), Text: "Черновики на проверке\nПоиск: /drafts слово"}
		for _, x := range items {
			d.Options = append(d.Options, fmt.Sprint(x["text"]))
			d.IDs = append(d.IDs, fmt.Sprint(x["id"]))
			preview := ""
			if x["first"] != nil {
				preview = fmt.Sprint(x["first"])
			}
			if x["second"] != nil {
				preview += "\n\n" + fmt.Sprint(x["second"])
			}
			d.Previews = append(d.Previews, preview)
		}
		b.card(ctx, token, tg, chat, edit, "draft_list", d)
	case "/schools":
		result, err = b.app.Schools(ctx, p)
		if err == nil {
			lines := []string{}
			for _, x := range objects(result.Value) {
				lines = append(lines, fmt.Sprintf("%v\nID: %v", x["name"], x["id"]))
			}
			b.page(ctx, token, tg, chat, edit, dialogue{Kind: "schools", Text: "Школы\n/school ID_преподавателя ID_школы"}, lines)
		}
	case "/school":
		args := strings.Fields(arg)
		if len(args) != 2 {
			b.send(token, chat, 0, "/school ID_преподавателя ID_школы", nil)
			return true
		}
		p.ID = args[0]
		_, err = b.app.AssignTeacherSchool(ctx, p, service.AssignTeacherSchoolInput{SchoolID: args[1]})
		if err == nil {
			b.send(token, chat, edit, "Школа назначена.", nil)
		}
	case "/role":
		args := strings.Fields(arg)
		if len(args) != 2 || !strings.Contains("|student|teacher|moderator|admin|", "|"+args[1]+"|") {
			b.send(token, chat, 0, "/role ID_пользователя student|teacher|moderator|admin", nil)
			return true
		}
		p.ID = args[0]
		_, err = b.app.SetRole(ctx, p, service.SetRoleInput{Role: args[1]})
		if err == nil {
			b.send(token, chat, edit, "Роль изменена.", nil)
		}
	}
	if err != nil {
		b.fail(token, chat, err)
	}
	return true
}
func (b *Bot) extraAction(ctx context.Context, token string, tg, chat, edit int64, p domain.Parameters, state string, d dialogue, action string) bool {
	if action == "audio" && d.Material != "" {
		p.ID = d.Material
		result, err := b.app.MaterialAudio(ctx, p)
		if err != nil {
			b.fail(token, chat, err)
			return true
		}
		if err = b.document(token, chat, *result.File, "Аудио исходного материала"); err != nil {
			b.fail(token, chat, err)
		}
		return true
	}
	if action == "prevoptions" || action == "nextoptions" {
		if (state == "draft_list" && p.Actor.Role != "admin") || ((state == "moderation" || strings.HasPrefix(state, "synonym_")) && !staff(p)) {
			b.send(token, chat, 0, "Нет доступа к этому разделу.", nil)
			return true
		}
		if action == "prevoptions" {
			d.Page--
		} else {
			d.Page++
		}
		if d.Page < 0 {
			d.Page = 0
		}
		if d.Page*6 >= len(d.Options) {
			d.Page = 0
		}
		b.card(ctx, token, tg, chat, edit, state, d)
		return true
	}

	if state == "list" && (action == "prevpage" || action == "nextpage") {
		if action == "prevpage" {
			d.Page--
		} else {
			d.Page++
		}
		p.Filters["langPair"] = d.Pair
		switch d.Kind {
		case "library":
			b.libraryPage(ctx, token, tg, chat, edit, p, d.Query, d.Page)
		case "vocabulary":
			b.vocabularyPage(ctx, token, tg, chat, edit, p, d.Query, d.Page)
		default:
			if (d.Kind == "classes" || d.Kind == "class") && p.Actor.Role != "teacher" && p.Actor.Role != "admin" || d.Kind == "schools" && p.Actor.Role != "admin" {
				b.send(token, chat, 0, "Нет доступа к этому разделу.", nil)
				return true
			}
			// Recheck class membership before showing the persisted next page.
			if d.Kind == "class" {
				p.ID = d.ID
				if _, err := b.app.ClassStudents(ctx, p); err != nil {
					b.fail(token, chat, err)
					return true
				}
			}
			b.page(ctx, token, tg, chat, edit, d, d.Lines)
		}
		return true
	}
	if state == "synonym_target" || state == "synonym_source" {
		if !staff(p) {
			b.send(token, chat, 0, "Нет доступа к модерации.", nil)
			return true
		}
		index, err := strconv.Atoi(action)
		if err != nil || index < 0 || index >= len(d.IDs) {
			return true
		}
		if state == "synonym_target" {
			d.Session = d.IDs[index]
			d.IDs = append(d.IDs[:index], d.IDs[index+1:]...)
			d.Options = append(d.Options[:index], d.Options[index+1:]...)
			d.Text = "Объединить вариант"
			d.Page = 0
			d.Nonce = security.UUID()
			b.card(ctx, token, tg, chat, edit, "synonym_source", d)
			return true
		}
		d.Query = d.IDs[index]
		d.Nonce = security.UUID()
		if err = b.save(ctx, tg, "synonym_confirm", d); err != nil {
			b.fail(token, chat, err)
			return true
		}
		b.send(token, chat, edit, "Подтвердите объединение равнозначных переводов.", keyboard{{btn("Добавить синоним", "act:"+d.Nonce+":merge")}, {btn("Отмена", "go:start")}})
		return true
	}
	if state == "synonym_confirm" && action == "merge" {
		if !staff(p) {
			b.send(token, chat, 0, "Нет доступа к модерации.", nil)
			return true
		}
		p.ID = d.ID
		_, err := b.app.MergeCandidates(ctx, p, service.MergeCandidatesInput{CanonicalID: d.Session, CandidateID: d.Query})
		if err != nil {
			b.fail(token, chat, err)
			return true
		}
		_ = b.save(ctx, tg, "idle", dialogue{})
		b.send(token, chat, edit, "Синоним добавлен.", menu())
		return true
	}
	if state == "draft_list" {
		if p.Actor.Role != "admin" {
			b.send(token, chat, 0, "Нет доступа к черновикам.", nil)
			return true
		}
		index, err := strconv.Atoi(action)
		if err != nil || index < 0 || index >= len(d.IDs) {
			return true
		}
		d.ID = d.IDs[index]
		d.Text = d.Options[index]
		d.Nonce = security.UUID()
		_ = b.save(ctx, tg, "draft", d)
		b.draftCard(token, chat, edit, d, "Черновик\n\n"+d.Text+"\n\n"+d.Previews[index])
		return true
	}
	if state == "draft" {
		if p.Actor.Role != "admin" {
			b.send(token, chat, 0, "Нет доступа к черновикам.", nil)
			return true
		}
		p.ID = d.ID
		p.Filters["langPair"] = d.Pair
		var err error
		switch action {
		case "generate":
			var result domain.Result
			result, err = b.app.GenerateLiteratureCandidates(ctx, p)
			if err == nil {
				v := result.Value.(domain.Object)
				b.draftCard(token, chat, edit, d, fmt.Sprintf("%s\n\nВариант 1: %v\n\nВариант 2: %v", d.Text, v["first"], v["second"]))
			}
		case "publish":
			_, err = b.app.PublishLiteratureFragment(ctx, p, service.PublishLiteratureFragmentInput{LanguagePair: d.Pair})
			if err == nil {
				_ = b.save(ctx, tg, "idle", dialogue{})
				b.send(token, chat, edit, "Фрагмент опубликован для голосования.", keyboard{{btn("Черновики", "go:drafts")}})
			}
		case "reject":
			_, err = b.app.RejectLiteratureFragment(ctx, p)
			if err == nil {
				_ = b.save(ctx, tg, "idle", dialogue{})
				b.send(token, chat, edit, "Черновик отклонён.", keyboard{{btn("Черновики", "go:drafts")}})
			}
		case "edit":
			err = b.save(ctx, tg, "draft_edit", d)
			if err == nil {
				b.send(token, chat, edit, "Отправьте два потенциальных перевода, разделив их строкой ---", nil)
			}
		}
		if err != nil {
			b.fail(token, chat, err)
		}
		return true
	}
	return false
}
func (b *Bot) draftCard(token string, chat, edit int64, d dialogue, text string) {
	b.send(token, chat, edit, text, keyboard{{btn("Предложить переводы ИИ", "act:"+d.Nonce+":generate")}, {btn("Изменить переводы", "act:"+d.Nonce+":edit")}, {btn("Опубликовать", "act:"+d.Nonce+":publish"), btn("Отклонить", "act:"+d.Nonce+":reject")}, {btn("Черновики", "go:drafts")}})
}
