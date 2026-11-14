<script setup lang="ts">
import { ref, computed, onMounted } from "vue";
import SynonymManager from "./components/SynonymManager.vue";
import TranslationExercise from "./components/TranslationExercise.vue";
import AudioClip from "./components/AudioClip.vue";
import AudioImport from "./components/AudioImport.vue";
import {
  BookOpen,
  GraduationCap,
  Trophy,
  Flame,
  Star,
  ShieldCheck,
  ArrowRight,
  Check,
  Sparkles,
  LogOut,
  UserRound,
  Home,
  ListChecks,
  Library,
  School,
  Menu,
  X,
  Download,
  Users,
  Medal,
  Crown,
  Send,
  CircleCheck,
  BookHeart,
  Heart,
  Plus,
  LockKeyhole,
  RefreshCw,
} from "lucide-vue-next";
import {
  API,
  ApiError,
  api,
  uuid,
  type User,
  type Task,
  type Progress,
  type Achievement,
  type LeaderboardEntry,
  type Case,
  type School as SchoolType,
  type Material,
  type Translation,
  type DailyQuest,
  type DailyQuestsResponse,
  type AnswerResult,
} from "./api";
type Tab =
  | "home"
  | "learn"
  | "leaderboard"
  | "library"
  | "schools"
  | "profile"
  | "moderation"
  | "community"
  | "vocabulary";
const community = ref<{id:string;text:string;candidates:{id:string;translation:string;votes:number}[]}[]>([]);
const proposals = ref<Record<string,string>>({});
type VocabularyEntry={id:string;sourceText:string;translation:string;languagePair:string};
type ReviewResult={correct:boolean;correctTranslation:string;xpEarned:number};
type ReviewCard={sessionId:string;fragmentId:string;sourceText:string;options:string[]};
const vocabulary = ref<VocabularyEntry[]>([]);
const vocabularySearch = ref("");
const activeReview = ref<ReviewCard|null>(null);
const reviewResult = ref<ReviewResult|null>(null);
const reviewSelection = ref("");
const taskSelection = ref("");
const filteredVocabulary = computed(() => vocabulary.value.filter(v =>
 (v.sourceText + " " + v.translation).toLowerCase().includes(vocabularySearch.value.toLowerCase())));
const exerciseQuests = computed(() => dailyQuests.value.filter(q=>q.category === "exercises"));
const translationQuests = computed(() => dailyQuests.value.filter(q=>q.category === "translations"));
const managedClass = ref("");
async function loadCommunity() {
 community.value = await api(`/community/translations?langPair=${encodeURIComponent(chosenPair.value)}`);
}
async function voteTranslation(id:string,translation:string) {
 if(!translation.trim()) return;
 await safe(async()=>{
  await api(`/community/fragments/${id}/votes`,"POST",{translation,languagePair:chosenPair.value});
  await Promise.all([loadCommunity(),loadDailyQuests(),loadProfile()]);
  achievements.value=await api("/gamification/achievements");
  proposals.value[id]="";
  notice("Голос сохранён. После согласования перевод станет учебным заданием.");
 });
}
async function loadVocabulary() {
 vocabulary.value=await api(`/vocabulary?langPair=${encodeURIComponent(chosenPair.value)}`);
 activeReview.value=null;reviewResult.value=null;reviewSelection.value="";
}
async function startReview(id?:string) {
 const entry=id ? filteredVocabulary.value.find(v=>v.id===id) : filteredVocabulary.value[0];
 if(!entry)return;
 activeReview.value=await api(`/vocabulary/${entry.id}/practice?langPair=${encodeURIComponent(chosenPair.value)}`);
 reviewResult.value=null;reviewSelection.value="";
}
async function nextReview() {
 if(!activeReview.value)return;
 const index=filteredVocabulary.value.findIndex(v=>v.id===activeReview.value?.fragmentId);
 const next=filteredVocabulary.value[index+1];
 if(next)await startReview(next.id);else{activeReview.value=null;reviewResult.value=null;}
}
async function repeatVocabulary(translation:string) {
 if(!activeReview.value||reviewResult.value)return;
 await safe(async()=>{
  reviewSelection.value=translation;
  reviewResult.value=await api(`/vocabulary/${activeReview.value!.fragmentId}/review`,"POST",{sessionId:activeReview.value!.sessionId,translation,languagePair:chosenPair.value});
  await loadProfile();
  achievements.value=await api("/gamification/achievements");
 });
}
async function manageClass(id:string) {
 classStats.value=null;
 managedClass.value=id;
 classStudents.value=await api(`/classes/${id}/students`);
}
const tab = ref<Tab>("home");
const token = ref(localStorage.getItem("bashkir_token") || "");
const user = ref<User | null>(null);
const progress = ref<Progress | null>(null);
const task = ref<Task | null>(null);
const taskMessage = ref("");
const dailyQuests = ref<DailyQuest[]>([]);
const lastAnswer = ref<AnswerResult | null>(null);
const achievements = ref<Achievement[]>([]);
const leaders = ref<LeaderboardEntry[]>([]);
const schools = ref<SchoolType[]>([]);
const languagePairs = ref<LanguagePair[]>([]);
const allLanguagePairs = ref<LanguagePair[]>([]);
const chosenPair = ref("ba-ru");
const registerPair = ref("ba-ru");
const seedPair = ref("ba-ru");
const newPair = ref({
  sourceLang: "ba",
  targetLang: "en",
  name: "Башкирский → Английский",
});
type LanguagePair = {
  code: string;
  sourceLang: string;
  targetLang: string;
  name: string;
  active: boolean;
};

const materials = ref<Material[]>([]);
const translations = ref<Translation[]>([]);
const librarySearch=ref("");
const draftsSearch=ref("");
let librarySearchTimer:ReturnType<typeof setTimeout>|undefined;
let draftSearchTimer:ReturnType<typeof setTimeout>|undefined;
async function loadLibrary(){
 if(!user.value)return;
 const query=librarySearch.value;
 const items=await api<Translation[]>(`/translations?q=${encodeURIComponent(query)}`);
 if(query===librarySearch.value)translations.value=items;
}
function searchLibrary(){clearTimeout(librarySearchTimer);librarySearchTimer=setTimeout(()=>safe(loadLibrary),250);}
function searchDrafts(){clearTimeout(draftSearchTimer);draftSearchTimer=setTimeout(()=>safe(loadLiteratureDrafts),250);}
async function synonymsChanged(){await loadLibrary();if(isStaff.value)cases.value=await api("/moderation/cases");}

const cases = ref<Case[]>([]);
const classes = ref<{ id: string; name: string; school: string }[]>([]);
const classStats = ref<Record<string, unknown> | null>(null);
const classStudents = ref<
  {
    userId: string;
    displayName: string;
    totalXp: number;
    completedTasks: number;
  }[]
>([]);
const authMode = ref<"login" | "register">("register");
const form = ref({ email: "", password: "", displayName: "" });
const toast = ref("");
const loading = ref(false);
const authError = ref("");
const mobileNav = ref(false);
const boardScope = ref("global");
const boardPeriod = ref("weekly");
const boardMetric = ref("xp");
const studentRegistration = ref({ email: "", password: "", displayName: "" });
const schoolName = ref("");
const newClassName = ref("");
const selectedSchool = ref("");
const profileSchool = ref("");
const studentToAdd = ref("");
const newMaterial = ref({
  title: "",
  type: "text",
  license: "demo / educational",
  description: "",
});
const newFragment = ref({
  materialId: "",
  textBa: "",
  sourceLang: "ba",
  chapter: "",
});
const createdFragmentId = ref("");
const createdFragmentSource = ref("ba");
const seedTranslation = ref("");
const newRoleUserId = ref("");
const newRole = ref("teacher");
const teacherToAssign = ref("");
const teacherSchool = ref("");
const assignedSchoolName = computed(()=>schools.value.find(s=>s.id===user.value?.schoolId)?.name || "Школа пока не назначена");
async function assignTeacherSchool() {
 if(!teacherToAssign.value || !teacherSchool.value)return;
 await safe(async()=>{
  await api(`/admin/teachers/${teacherToAssign.value}/school`,"PUT",{schoolId:teacherSchool.value});
  notice("Школа преподавателя назначена");
  if(teacherToAssign.value===user.value?.id) await loadProfile();
 });
}
const resolveCandidate = ref("");
const moderatorTranslation=ref("");
async function proposeModeratorTranslation(){
 const item=cases.value.find(c=>c.id===selectedCase.value);
 if(!item||!moderatorTranslation.value.trim())return;
 await safe(async()=>{
  const created=await api<{id:string}>(`/fragments/${item.fragmentId}/candidates`,"POST",{translation:moderatorTranslation.value.trim(),languagePair:item.langPair});
  await loadCandidates(item.id);resolveCandidate.value=created.id;moderatorTranslation.value="";
 });
}
const selectedCase = ref("");
const selectedReviewCase=computed(()=>cases.value.find(c=>c.id===selectedCase.value));
async function refreshCaseSynonyms(){const id=selectedCase.value;cases.value=await api("/moderation/cases");if(cases.value.find(c=>c.id===id)?.status!=="open"){selectedCase.value="";candidates.value=[];return;}await loadCandidates(id);}

const candidates = ref<{ id: string; translation: string; votes: number }[]>(
  [],
);
const linkCode = ref("");
type LiteratureDraft = {
  id: string;
  text: string;
  title: string;
  chapter: string;
  candidates: number;
  status: string;
  sourceLang: string;
  first?: string | null;
  second?: string | null;
};
const literatureDrafts = ref<LiteratureDraft[]>([]);
const literatureFile = ref<File | null>(null);
const literatureText = ref("");
const literatureSegmentMode = ref<"sentence" | "paragraph">("sentence");
const literatureRightsConfirmed = ref(false);
const literatureMeta = ref({
  title: "",
  author: "",
  copyrightNote: "",
  sourceLang: "ba",
});
const literaturePair = ref("ba-ru");
const literatureBusy = ref("");
const literatureResultsPair = ref("");
const literatureAIResults = ref<
  Record<
    string,
    { first: string; second: string }
  >
>({});
function onLiteratureFile(event: Event) {
  literatureFile.value = (event.target as HTMLInputElement).files?.[0] || null;
}
async function loadLiteratureDrafts() {
  if (user.value?.role === "admin") {
    const pair = literaturePair.value;
    const query=draftsSearch.value;
    const drafts = await api<LiteratureDraft[]>(
      `/admin/literature/drafts?langPair=${encodeURIComponent(pair)}&q=${encodeURIComponent(query)}`,
    );
    if (pair !== literaturePair.value || query!==draftsSearch.value) return;
    if (literatureResultsPair.value !== pair) {
      literatureAIResults.value = {};
      literatureResultsPair.value = pair;
    }
    literatureDrafts.value = drafts;
    for (const draft of literatureDrafts.value) {
      if (!literatureAIResults.value[draft.id])
        literatureAIResults.value[draft.id] = {
          first: draft.first || "",
          second: draft.second || "",
        };
    }
  }
}
async function uploadLiterature() {
  await safe(async () => {
    const payload = new FormData();
    for (const [key, value] of Object.entries(literatureMeta.value))
      payload.append(key, value);
    payload.append("segmentMode", literatureSegmentMode.value);
    payload.append("rightsConfirmed", String(literatureRightsConfirmed.value));
    if (literatureFile.value) payload.append("file", literatureFile.value);
    else payload.append("text", literatureText.value);
    const result = await fetch(`${API}/admin/literature/import`, {
      method: "POST",
      headers: { Authorization: `Bearer ${token.value}` },
      body: payload,
    });
    const data = await result.json().catch(() => ({}));
    if (!result.ok)
      throw new Error(
        data?.error?.message || `Ошибка импорта ${result.status}`,
      );
    literatureMeta.value = {
      title: "",
      author: "",
      copyrightNote: "",
      sourceLang: "ba",
    };
    literatureText.value = "";
    literatureFile.value = null;
    literatureRightsConfirmed.value = false;
    await loadLiteratureDrafts();
    notice(`Исходный текст загружен: ${data.fragmentsCreated} черновиков`);
  });
}
async function generateLiterature(id: string) {
  literatureBusy.value = id;
  try {
    const result = await api<{
      first: string;
      second: string;
    }>(
      `/admin/literature/fragments/${id}/generate?langPair=${encodeURIComponent(literaturePair.value)}`,
      "POST",
      {},
    );
    literatureAIResults.value[id] = result;
    await loadLiteratureDrafts();
    notice("Два потенциальных перевода готовы.");
  } catch (e) {
    notice(e instanceof Error ? e.message : "Ошибка ИИ");
  } finally {
    literatureBusy.value = "";
  }
}
async function saveLiteratureTranslations(id: string) {
  await safe(async () => {
    const translations = literatureAIResults.value[id];
    if (!translations) return;
    await api(`/admin/literature/fragments/${id}/translations`, "PUT", {
      languagePair: literaturePair.value,
      ...translations,
    });
    await loadLiteratureDrafts();
    notice("Проверенные варианты сохранены");
  });
}
async function registerClassStudent() {
  if (!managedClass.value) return;
  await safe(async () => {
    await api(`/classes/${managedClass.value}/register-student`, "POST", {
      ...studentRegistration.value,
      languagePair: chosenPair.value,
    });
    studentRegistration.value = { email: "", password: "", displayName: "" };
    await manageClass(managedClass.value);
    notice("Ученик зарегистрирован");
  });
}
async function createSchool() {
  await safe(async () => {
    await api("/schools", "POST", { name: schoolName.value });
    schools.value = await api("/schools");
    schoolName.value = "";
    notice("Школа создана");
  });
}
async function moderateLiterature(id: string, action: "publish" | "reject") {
  literatureBusy.value = id;
  try {
    if(action === "publish") {
      await api(`/admin/literature/fragments/${id}/translations`,"PUT",{languagePair:literaturePair.value,...literatureAIResults.value[id]});
    }
    await api(
      `/admin/literature/fragments/${id}/${action}`,
      "POST",
      action === "publish" ? { languagePair: literaturePair.value } : {},
    );
    await loadLiteratureDrafts();
    notice(action === "publish" ? "Фрагмент опубликован" : "Фрагмент отклонён");
  } catch (e) {
    notice(e instanceof Error ? e.message : "Ошибка модерации");
  } finally {
    literatureBusy.value = "";
  }
}
const isStaff = computed(() =>
  ["admin", "moderator"].includes(user.value?.role || ""),
);
const isTeacher = computed(() =>
  ["admin", "teacher"].includes(user.value?.role || ""),
);
const nav = computed(
  () =>
    [
      { id: "home", title: "Главная", icon: Home },
      { id: "learn", title: "Задания", icon: BookOpen },
      { id: "leaderboard", title: "Рейтинг", icon: Trophy },
      { id: "community", title: "Мастерская переводов", icon: Users },
      { id: "library", title: "Библиотека переводов", icon: Library },
      { id: "vocabulary", title: "Мой словарь", icon: BookHeart },
      { id: "schools", title: "Школы", icon: School },
      { id: "profile", title: "Профиль", icon: UserRound },
      ...(isStaff.value
        ? [{ id: "moderation", title: "Панель управления", icon: ShieldCheck }]
        : []),
    ] as { id: Tab; title: string; icon: typeof Home }[],
);
function notice(text: string) {
  toast.value = text;
  setTimeout(() => {
    if (toast.value === text) toast.value = "";
  }, 4400);
}
function logout() {
 clearTimeout(librarySearchTimer);clearTimeout(draftSearchTimer);librarySearch.value="";draftsSearch.value="";
  localStorage.removeItem("bashkir_token");
  token.value = "";
  user.value = null;
  task.value = null;
  dailyQuests.value = [];
  vocabulary.value = []; community.value = []; activeReview.value = null; reviewResult.value = null; managedClass.value = "";
  tab.value = "home";
  notice("Вы вышли из аккаунта");
}
async function safe(fn: () => Promise<void>) {
  loading.value = true;
  try {
    await fn();
  } catch (e) {
    notice(e instanceof Error ? e.message : "Произошла ошибка");
  } finally {
    loading.value = false;
  }
}
async function refreshPairs() {
  languagePairs.value = await api<LanguagePair[]>("/language-pairs");
  if (isStaff.value && user.value?.role === "admin")
    allLanguagePairs.value = await api<LanguagePair[]>("/admin/language-pairs");
  if (!languagePairs.value.find((x) => x.code === registerPair.value))
    registerPair.value = languagePairs.value[0]?.code || "ba-ru";
}
async function loadProfile() {
  user.value = await api<User>("/users/me");
  chosenPair.value = user.value.languagePair;
  progress.value = await api<Progress>("/gamification/me");
}
async function createLanguagePair() {
  await safe(async () => {
    const created = await api<LanguagePair>(
      "/admin/language-pairs",
      "POST",
      newPair.value,
    );
    await refreshPairs();
    seedPair.value = created.code;
    notice("Языковая пара добавлена. Теперь загрузите для неё переводы.");
  });
}
async function togglePair(item: LanguagePair) {
  await safe(async () => {
    await api(`/admin/language-pairs/${item.code}`, "PATCH", {
      active: !item.active,
    });
    await refreshPairs();
    notice("Статус языковой пары изменён");
  });
}
async function updatePairName(item: LanguagePair) {
  const name = prompt("Новое название пары", item.name);
  if (!name || name === item.name) return;
  await safe(async () => {
    await api(`/admin/language-pairs/${item.code}`, "PATCH", { name });
    await refreshPairs();
    notice("Название изменено");
  });
}
async function savePair() {
  await safe(async () => {
    await api("/users/me", "PATCH", { languagePair: chosenPair.value });
    await loadProfile();
    task.value = null;
    if (tab.value === "learn") await loadTask();
    notice("Языковая пара сохранена");
  });
}

async function loadDailyQuests() {
  dailyQuests.value = (await api<DailyQuestsResponse>("/daily-quests")).quests;
}
async function loadAll() {
  await loadProfile();
  await loadDailyQuests();
  await refreshPairs();
  const [a, s, m, t] = await Promise.all([
    api<Achievement[]>("/gamification/achievements"),
    api<SchoolType[]>("/schools"),
    api<Material[]>("/materials"),
    api<Translation[]>("/translations"),
  ]);
  achievements.value = a;
  schools.value = s;
  profileSchool.value = user.value?.schoolId || "";
  materials.value = m;
  translations.value = t;
  if (isTeacher.value) classes.value = await api("/classes");
  if (isStaff.value) cases.value = await api("/moderation/cases");
  if (user.value?.role === "admin") await loadLiteratureDrafts();
}
async function authenticate() {
  authError.value = "";
  loading.value = true;
  try {
    const path =
      authMode.value === "register" ? "/auth/register" : "/auth/login";
    const body =
      authMode.value === "register"
        ? { ...form.value, languagePair: registerPair.value }
        : { email: form.value.email, password: form.value.password };
    const result = await api<{ accessToken: string; user: User }>(
      path,
      "POST",
      body,
    );
    localStorage.setItem("bashkir_token", result.accessToken);
    token.value = result.accessToken;
    await loadAll();
    notice("Рәхим итегеҙ! Добро пожаловать!");
  } catch (e) {
    localStorage.removeItem("bashkir_token");
    token.value = "";
    user.value = null;
    authError.value =
      e instanceof Error ? e.message : "Не удалось войти. Попробуйте ещё раз.";
  } finally {
    loading.value = false;
  }
}
async function navigate(t: Tab) {
  tab.value = t;
  mobileNav.value = false;
  if (t === "learn")
    await safe(async () => {
      await loadDailyQuests();
      await loadTask();
    });
  if (t === "home") await safe(loadDailyQuests);
  if (t === "community") await safe(async()=>{await Promise.all([loadCommunity(),loadDailyQuests()]);});
  if (t === "vocabulary") await safe(loadVocabulary);
  if (t === "leaderboard") await safe(loadLeaders);
  if (t === "library")
    await safe(async () => {
      await loadLibrary();
    });
  if (t === "moderation")
    await safe(async () => {
      cases.value = await api("/moderation/cases");
      await loadLiteratureDrafts();
    });
}
async function loadTask() {
  lastAnswer.value = null;
  taskSelection.value="";
  task.value = null;
  taskMessage.value = "";
  try {
    task.value = await api<Task>(`/tasks/daily?langPair=${encodeURIComponent(chosenPair.value)}`);
  } catch (error) {
    taskMessage.value = error instanceof Error ? error.message : "Не удалось загрузить задание";
  }
}

async function submitChoice(translation:string) {
 await safe(async()=>{
  if(!task.value||lastAnswer.value)return;
  taskSelection.value=translation;
  lastAnswer.value=await api<AnswerResult>(`/tasks/${task.value.taskId}/answers`,"POST",{answerType:"choice",translation,idempotencyKey:uuid()});
  await Promise.all([loadProfile(),loadDailyQuests()]);
  achievements.value=await api("/gamification/achievements");
  notice(lastAnswer.value.correct ? "Правильно!" : "Неправильно. Посмотрите верный перевод.");
 });
}
async function loadLeaders() {
  const res = await api<{ entries: LeaderboardEntry[] }>(
    `/leaderboards?scope=${boardScope.value}&period=${boardPeriod.value}&metric=${boardMetric.value}`,
  );
  leaders.value = res.entries;
}
async function exportData(format: "csv" | "json") {
  await safe(async () => {
    const url = `${API}/translations/export?format=${format}`;
    const res = await fetch(url, {
      headers: { Authorization: `Bearer ${token.value}` },
    });
    if (!res.ok) throw new Error("Не удалось выгрузить переводы");
    const blob = await res.blob();
    const a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    a.download = `bashkir-translations.${format}`;
    a.click();
    URL.revokeObjectURL(a.href);
  });
}
async function createClass() {
  if (!(user.value?.role === "admin" ? selectedSchool.value : user.value?.schoolId) || !newClassName.value) return;
  await safe(async () => {
    await api("/classes", "POST", {
      schoolId: user.value?.role === "admin" ? selectedSchool.value : undefined,
      name: newClassName.value,
    });
    classes.value = await api("/classes");
    newClassName.value = "";
    notice("Класс создан");
  });
}
async function showClass(id: string) {
  await safe(async () => {
    managedClass.value="";
    classStats.value = await api(`/classes/${id}/statistics`);
    classStudents.value = await api(`/classes/${id}/students`);
  });
}
async function addStudent() {
  if (!managedClass.value || !studentToAdd.value) return;
  await safe(async () => {
    await api(`/classes/${managedClass.value}/students`, "POST", {
      studentId: studentToAdd.value,
    });
    await manageClass(managedClass.value);
    studentToAdd.value = "";
    notice("Ученик добавлен");
  });
}
async function createMaterial() {
  await safe(async () => {
    await api("/materials", "POST", newMaterial.value);
    materials.value = await api("/materials");
    newMaterial.value = {
      title: "",
      type: "text",
      license: "demo / educational",
      description: "",
    };
    notice("Материал добавлен");
  });
}
async function createFragment() {
  await safe(async () => {
    const data = await api<{ id: string }>(
      "/fragments",
      "POST",
      newFragment.value,
    );
    createdFragmentId.value = data.id;
    createdFragmentSource.value = newFragment.value.sourceLang;
    const availablePairs = languagePairs.value.filter(p => p.sourceLang === createdFragmentSource.value);
    seedPair.value = availablePairs.find(p => p.code === chosenPair.value)?.code
      || availablePairs.find(p => p.code === "ba-ru")?.code
      || availablePairs[0]?.code || "";
    newFragment.value = {
      materialId: "",
      textBa: "",
      sourceLang: "ba",
      chapter: "",
    };
    notice("Фрагмент создан. Добавьте исходный перевод ниже.");
  });
}
async function createSeedTranslation() {
  if (!createdFragmentId.value || !seedTranslation.value.trim()) return;
  await safe(async () => {
    await api(`/fragments/${createdFragmentId.value}/candidates`, "POST", {
      translation: seedTranslation.value.trim(),
      languagePair: seedPair.value,
    });
    seedTranslation.value = "";
    await loadLiteratureDrafts();
    notice(
      "Вариант сохранён. В черновиках укажите потенциальные переводы и опубликуйте фрагмент.",
    );
  });
}
async function changeRole() {
  if (!newRoleUserId.value) return;
  await safe(async () => {
    await api(`/users/${newRoleUserId.value}/role`, "POST", {
      role: newRole.value,
    });
    newRoleUserId.value = "";
    notice("Роль обновлена");
  });
}
async function loadCandidates(id: string) {
  selectedCase.value = id;
  await safe(async () => {
    const c = cases.value.find((x) => x.id === id);
    if (!c) return;
    candidates.value = await api(
      `/fragments/${c.fragmentId}/candidates?langPair=${encodeURIComponent(c.langPair)}`,
    );
    resolveCandidate.value = candidates.value[0]?.id || "";
  });
}
async function resolve() {
  if (!resolveCandidate.value) return;
  await safe(async () => {
    await api(`/moderation/cases/${selectedCase.value}/resolve`, "POST", {
      candidateId: resolveCandidate.value,
    });
    cases.value = await api("/moderation/cases");
    await loadLibrary();
    candidates.value = [];
    selectedCase.value = "";
    notice("Перевод утверждён");
  });
}
async function updateSchool() {
  await safe(async () => {
    await api("/users/me", "PATCH", {
      schoolId: profileSchool.value || undefined,
      clearSchool: !profileSchool.value,
    });
    await loadProfile();
    notice("Школа сохранена");
  });
}
async function getLink() {
  await safe(async () => {
    const data = await api<{ code: string }>("/users/me/link-code");
    linkCode.value = data.code;
  });
}
onMounted(async () => {
  try {
    if (token.value) {
      await loadAll();
    } else {
      await refreshPairs();
    }
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) logout();
    else
      notice(
        error instanceof Error ? error.message : "Не удалось загрузить данные",
      );
  }
});
</script>
<template>
  <div v-if="!token" class="auth-layout">
    <div class="auth-hero">
      <div class="auth-hero-inner">
        <div class="brand auth-brand">
          <div class="brand-icon"><BookHeart :size="27" /></div>
          <span>телем<span class="brand-accent">күпер</span></span>
        </div>
        <div class="hero-art">
          <div class="hero-orbit orbit-one"></div>
          <div class="hero-orbit orbit-two"></div>
          <div class="hero-mascot">Ә</div>
          <div class="floating-card top">
            <Flame :size="22" /> 7 дней подряд
          </div>
          <div class="floating-card bottom"><Star :size="20" /> +10 XP</div>
        </div>
        <div class="eyebrow light">ЯЗЫК, КОТОРЫЙ НАС ОБЪЕДИНЯЕТ</div>
        <h1>Каждое слово<br />имеет <em>значение.</em></h1>
        <p>
          Изучайте башкирский, сохраняйте переводы и открывайте язык заново.
          Маленький шаг каждый день — большой вклад в будущее.
        </p>
        <div class="hero-stats">
          <div><strong>5 мин</strong><span>в день</span></div>
          <div><strong>+10 XP</strong><span>за задание</span></div>
          <div><strong>∞</strong><span>новых слов</span></div>
        </div>
      </div>
    </div>
    <div class="auth-side">
      <div class="auth-container">
        <div class="mobile-auth-logo brand">
          <div class="brand-icon"><BookHeart :size="23" /></div>
          телем<span class="brand-accent">күпер</span>
        </div>
        <div class="auth-header">
          <span class="pill pill-green"
            ><Sparkles :size="14" /> Начните бесплатно</span
          >
          <h2>
            {{
              authMode === "register"
                ? "Создайте свой аккаунт"
                : "С возвращением!"
            }}
          </h2>
          <p>
            {{
              authMode === "register"
                ? "Ваша история изучения языка начинается здесь."
                : "Продолжайте там, где остановились."
            }}
          </p>
        </div>
        <form class="auth-form" @submit.prevent="authenticate">
          <p
            v-if="authError"
            class="form-error"
            role="alert"
            aria-live="polite"
          >
            {{ authError }}
          </p>
          <label v-if="authMode === 'register'"
            >Как вас зовут?<input
              v-model="form.displayName"
              placeholder="Ваше имя"
              required
              minlength="2" /></label
          ><label
            >Электронная почта<input
              v-model="form.email"
              placeholder="student@example.com"
              type="email"
              autocomplete="email"
              required /></label
          ><label
            >Пароль<input
              v-model="form.password"
              :autocomplete="
                authMode === 'register' ? 'new-password' : 'current-password'
              "
              placeholder="Не менее 8 символов"
              type="password"
              required
              minlength="8" /></label
          ><label v-if="authMode === 'register'"
            >Направление перевода<select v-model="registerPair">
              <option
                v-for="pair in languagePairs"
                :key="pair.code"
                :value="pair.code"
              >
                {{ pair.name }}
              </option>
            </select></label
          ><button
            class="btn btn-primary large"
            :disabled="loading"
            type="submit"
          >
            {{
              loading
                ? "Подождите..."
                : authMode === "register"
                  ? "Создать аккаунт"
                  : "Войти"
            }}
            <ArrowRight :size="19" />
          </button>
        </form>
        <p class="auth-switch">
          {{
            authMode === "register" ? "Уже есть аккаунт?" : "Ещё нет аккаунта?"
          }}
          <button
            @click="
              authMode = authMode === 'register' ? 'login' : 'register';
              authError = '';
            "
          >
            {{ authMode === "register" ? "Войти" : "Зарегистрироваться" }}
          </button>
        </p>
        <div class="auth-foot">Учимся и сохраняем языки вместе</div>
      </div>
    </div>
  </div>
  <div v-else class="app-shell">
    <aside class="sidebar" :class="{ 'sidebar-open': mobileNav }">
      <div class="brand sidebar-brand" @click="navigate('home')">
        <div class="brand-icon"><BookHeart :size="26" /></div>
        <span>телем<span class="brand-accent">күпер</span></span>
      </div>
      <div class="sidebar-heading">МЕНЮ</div>
      <nav class="navigation">
        <button
          v-for="item in nav"
          :key="item.id"
          :class="['nav-item', { active: tab === item.id }]"
          @click="navigate(item.id)"
        >
          <component :is="item.icon" :size="20" /><span>{{ item.title }}</span
          ><span
            v-if="
              item.id === 'moderation' &&
              cases.filter((x) => x.status === 'open').length
            "
            class="nav-count"
            >{{ cases.filter((x) => x.status === "open").length }}</span
          >
        </button>
      </nav>
      <div class="sidebar-bottom">
        <div class="sidebar-challenge">
          <div class="challenge-top"><Flame :size="19" /> ВАША СЕРИЯ</div>
          <div class="challenge-count">
            {{ progress?.streak || 0 }} <span>дней</span>
          </div>
          <div class="challenge-caption">Возвращайтесь каждый день!</div>
        </div>
        <button class="nav-item logout" @click="logout">
          <LogOut :size="19" /><span>Выйти</span>
        </button>
      </div>
    </aside>
    <div
      class="mobile-overlay"
      v-if="mobileNav"
      @click="mobileNav = false"
    ></div>
    <div class="main-area">
      <header class="topbar">
        <button class="mobile-menu" @click="mobileNav = !mobileNav">
          <Menu :size="24" />
        </button>
        <div class="breadcrumb">
          <span>Башкирская языковая школа</span><span class="bread-sep">/</span
          ><strong>{{ nav.find((n) => n.id === tab)?.title }}</strong>
        </div>
        <div class="topbar-right">
          <span class="language-pill">Башкирский → Русский</span
          ><span class="stat-chip flame"
            ><Flame :size="18" /> {{ progress?.streak || 0 }}</span
          ><span class="stat-chip xp"
            ><Star :size="18" /> {{ progress?.xp || 0 }} XP</span
          ><button class="avatar" @click="navigate('profile')">
            {{ user?.displayName?.charAt(0).toUpperCase() }}
          </button>
        </div>
      </header>
      <main class="content">
        <template v-if="tab === 'home'"
          ><div class="welcome-header">
            <div>
              <div class="eyebrow">ХӘЙЕРЛЕ КӨН! · ДОБРОГО ДНЯ!</div>
              <h1>
                С возвращением, {{ user?.displayName }}
                <span class="wave"></span>
              </h1>
              <p>
                Каждое выполненное задание помогает сохранить башкирский язык.
              </p>
            </div>
            <div class="today-tag">
              <span class="pulse-dot"></span> Ваш день изучения
            </div>
          </div>
          <div class="dashboard-grid">
            <div class="hero-panel">
              <div class="hero-panel-content">
                <span class="hero-label"
                  ><Sparkles :size="15" /> ВАШ ПУТЬ К ЗНАНИЯМ</span
                >
                <h2>Одно слово сегодня.<br />Тысяча завтра.</h2>
                <p>
                  Проверьте перевод, заработайте очки и пополните
                  личный словарь башкирского языка.
                </p>
                <button class="btn btn-white" @click="navigate('learn')">
                  Начать занятие <ArrowRight :size="18" />
                </button>
              </div>
              <div class="hero-illustration">
                <div class="book-back"></div>
                <div class="book-icon">Ә</div>
                <div class="spark s1">✦</div>
                <div class="spark s2">✧</div>
                <div class="spark s3">✦</div>
              </div>
            </div>
            <div class="level-panel card">
              <div class="section-label">
                <Crown :size="19" class="gold-text" /> ВАШ УРОВЕНЬ
              </div>
              <div class="level-number">
                {{ progress?.level || 1 }} <span>уровень</span>
              </div>
              <div class="level-description">Продолжайте в том же духе!</div>
              <div class="progress-track">
                <span
                  :style="{
                    width: ((progress?.xpInLevel || 0) / (progress?.xpForNextLevel || 200)) * 100 + '%',
                  }"
                ></span>
              </div>
              <div class="progress-caption">
                <span>{{ progress?.xpInLevel || 0 }} / {{ progress?.xpForNextLevel || 200 }} XP</span
                ><span>Следующий уровень</span>
              </div>
              <div class="level-footer">
                <span>Всего заработано</span
                ><strong>{{ progress?.xp || 0 }} XP</strong>
              </div>
            </div>
          </div>
          <div class="stat-grid">
            <div class="metric-card">
              <span class="metric-icon violet"><ListChecks :size="24" /></span>
              <div>
                <strong>{{ progress?.completedTasks || 0 }}</strong
                ><span>Заданий выполнено</span>
              </div>
            </div>
            <div class="metric-card">
              <span class="metric-icon orange"><Flame :size="24" /></span>
              <div>
                <strong>{{ progress?.streak || 0 }} дней</strong
                ><span>Текущая серия</span>
              </div>
            </div>
            <div class="metric-card">
              <span class="metric-icon green"><CircleCheck :size="24" /></span>
              <div>
                <strong>{{ progress?.confirmedContributions || 0 }}</strong
                ><span>Подтверждённых вкладов</span>
              </div>
            </div>
          </div>
          <section class="card section-card home-quests">
            <div class="section-head">
              <h3>Цели обучения</h3>
              <button class="text-link" @click="navigate('learn')">
                К заданиям <ArrowRight :size="15" />
              </button>
            </div>
            <div class="home-quest-list">
              <div
                v-for="q in exerciseQuests"
                :key="q.code"
                class="home-quest-row"
              >
                <Check v-if="q.rewarded" :size="18" /><BookOpen v-else :size="18" />
                <div>
                  <strong>{{ q.title }}</strong>
                  <div class="quest-meter">
                    <div
                      :style="{ width: (q.progress / q.goal) * 100 + '%' }"
                    ></div>
                  </div>
                </div>
                <span
                  >{{ q.progress }}/{{ q.goal }} · +{{ q.rewardXp }} XP</span
                >
              </div>
            </div>
          </section>
          <div class="two-col">
            <section class="card section-card">
              <div class="section-head">
                <h3>Ваши достижения</h3>
                <button class="text-link" @click="navigate('profile')">
                  Все достижения <ArrowRight :size="15" />
                </button>
              </div>
              <div class="achievement-list">
                <div
                  v-for="a in achievements"
                  :key="a.code"
                  class="achievement"
                  :class="{ locked: !a.unlocked }"
                >
                  <span class="achievement-icon"><Medal :size="23" /></span>
                  <div>
                    <strong>{{ a.name }}</strong
                    ><span>{{ a.description }}</span>
                  </div>
                  <component
                    :is="a.unlocked ? Check : LockKeyhole"
                    :size="17"
                    :class="a.unlocked ? 'green-text' : 'muted'"
                  />
                </div>
              </div>
            </section>
            <section class="card section-card story-card">
              <div class="section-head">
                <h3>Почему это важно?</h3>
                <BookHeart :size="21" class="green-text" />
              </div>
              <div class="story-quote">«Тел бар икән — халыҡ бар»</div>
              <p>
                В мастерской каждый согласованный перевод становится
                частью общей базы, которая поможет будущим поколениям сохранить
                и понять башкирскую речь.
              </p>
              <div class="story-foot">
                <Heart :size="17" /> Сохраняем язык вместе
              </div>
            </section>
          </div>
        </template>
        <template v-else-if="tab === 'learn'"
          ><AudioClip
            v-if="task?.source?.hasAudio"
            :key="task.taskId"
            :source="task.source"
          />
          <section class="card section-card">
            <div class="form-row">
              <label class="pair-label"
                >Языковая пара<select v-model="chosenPair" @change="savePair">
                  <option
                    v-for="pair in languagePairs"
                    :key="pair.code"
                    :value="pair.code"
                  >
                    {{ pair.name }}
                  </option>
                </select></label
              >
            </div>
            <p class="subtext">
              Для каждого направления учебный прогресс учитывается отдельно.
            </p>
          </section>
          <div class="page-heading">
            <div class="eyebrow">КАЖДЫЙ ДЕНЬ — НОВЫЕ ЦЕЛИ</div>
            <h1>Задания дня</h1>
            <p>
              Выполняйте переводы, закрывайте ежедневные цели и получайте
              бонусные XP!
            </p>
          </div>
          <section class="quest-grid" aria-label="Ежедневные цели">
            <article
              v-for="q in exerciseQuests"
              :key="q.code"
              class="quest-card card"
              :class="{ 'quest-done': q.rewarded }"
            >
              <div class="quest-card-top">
                <span class="quest-symbol"><BookOpen :size="22" /></span
                ><span class="quest-reward"
                  ><Star :size="15" /> +{{ q.rewardXp }} XP</span
                >
              </div>
              <h3>{{ q.title }}</h3>
              <p>{{ q.description }}</p>
              <div class="quest-meter">
                <div
                  :style="{ width: (q.progress / q.goal) * 100 + '%' }"
                ></div>
              </div>
              <div class="quest-bottom">
                <strong>{{ q.progress }} / {{ q.goal }}</strong
                ><span v-if="q.rewarded" class="quest-success"
                  ><Check :size="15" /> Получено</span
                ><span v-else>До награды</span>
              </div>
            </article>
          </section>
          <div class="lesson-wrap">
            <div class="lesson-card card" v-if="task">
              <div class="lesson-top">
                <span class="pill pill-green"
                  ><BookOpen :size="15" /> Перевод</span
                ><span class="lesson-reward"><Star :size="17" /> За верный ответ +10 XP</span>
              </div>
              <TranslationExercise :source-text="task.sourceText" :options="task.options" :selected="taskSelection" :result="lastAnswer" :busy="loading" @choose="submitChoice" @next="safe(loadTask)" />

            </div>
            <div v-else class="card empty-state">
              <BookOpen :size="40" />
              <h3>{{ taskMessage ? "Нет доступного задания" : "Загружаем упражнение" }}</h3>
              <p v-if="taskMessage">{{ taskMessage }} В задания попадают только утверждённые переводы.</p>
              <button v-if="taskMessage" class="btn btn-outline" @click="navigate('community')">Открыть мастерскую переводов</button>
              <button class="btn btn-primary" @click="safe(loadTask)">
                Обновить
              </button>
            </div>
            <div class="lesson-side">
              <div class="tip-card">
                <div class="tip-icon"><BookOpen :size="24" /></div>
                <h3>Как это работает?</h3>
                <p>
                  Выберите верный перевод из двух вариантов. Ответ проверяется по утверждённому переводу. Пройденные слова и фразы сохраняются в словаре.
                </p>
              </div>
              <div class="mini-card">
                <Flame :size="22" />
                <div>
                  <strong>{{ progress?.streak || 0 }} дней</strong
                  ><span>Ваша серия занятий</span>
                </div>
              </div>
            </div>
          </div></template
        >
        <template v-else-if="tab === 'community'">
          <div class="page-heading"><h1>Мастерская переводов</h1><p>Выберите перевод спорного слова или предложения либо предложите свой. После утверждения сообществом или модератором перевод станет доступен для обучения.</p></div>
          <label class="form-label">Языковая пара<select v-model="chosenPair" @change="safe(loadCommunity)"><option v-for="pair in languagePairs" :key="pair.code" :value="pair.code">{{ pair.name }}</option></select></label>
          <section class="quest-grid" aria-label="Цели переводов"><article v-for="q in translationQuests" :key="q.code" class="quest-card card"><h3>{{ q.title }}</h3><p>{{ q.description }}</p><strong>{{ q.progress }}/{{ q.goal }} · +{{ q.rewardXp }} XP</strong><span v-if="q.rewarded"> · Получено</span></article></section>
          <p v-if="!community.length" class="card section-card">Все доступные переводы рассмотрены. Загляните позже.</p>
          <article v-for="item in community" :key="item.id" class="card section-card">
            <h2>{{ item.text }}</h2>
            <div class="stack-form"><button v-for="candidate in item.candidates" :key="candidate.id" class="btn btn-outline" :disabled="loading" @click="voteTranslation(item.id,candidate.translation)">{{ candidate.translation }}</button></div>
            <form class="stack-form" @submit.prevent="voteTranslation(item.id,proposals[item.id] || '')"><label class="form-label">Свой перевод<textarea v-model="proposals[item.id]" maxlength="2000" required></textarea></label><button class="btn btn-primary" :disabled="loading">Предложить и проголосовать</button></form>
          </article>
        </template>
        <template v-else-if="tab === 'vocabulary'">
          <div class="page-heading"><h1>Мой словарь</h1></div>
          <div class="form-row"><select v-model="chosenPair" @change="safe(loadVocabulary)"><option v-for="pair in languagePairs" :key="pair.code" :value="pair.code">{{ pair.name }}</option></select><input v-model="vocabularySearch" placeholder="Найти слово или фразу"/><button v-if="!activeReview && filteredVocabulary.length" class="btn btn-primary" @click="safe(()=>startReview())">Повторить слова</button></div>
          <template v-if="activeReview">
            <div class="card lesson-card"><TranslationExercise :source-text="activeReview.sourceText" :options="activeReview.options" :selected="reviewSelection" :result="reviewResult" :busy="loading" @choose="repeatVocabulary" @next="safe(nextReview)" /></div>
            <button class="btn btn-ghost" @click="activeReview=null;reviewResult=null">К словарю</button>
          </template>
          <template v-else>
            <p v-if="!filteredVocabulary.length" class="card section-card">Словарь пуст или ничего не найдено. Выполните учебное задание, чтобы добавить слова и фразы.</p>
            <article v-for="entry in filteredVocabulary" :key="entry.id" class="card section-card vocabulary-entry">
              <div><h2>{{ entry.sourceText }}</h2><p>{{ entry.translation }}</p></div>

            </article>
          </template>
        </template>
        <template v-else-if="tab === 'leaderboard'"
          ><div class="page-heading">
            <div class="eyebrow">СОРЕВНУЙТЕСЬ И ВДОХНОВЛЯЙТЕСЬ</div>
            <h1>Таблица лидеров </h1>
            <p v-if="boardMetric === 'vocabulary'">
              Число уникальных слов в фрагментах с правильным ответом по
              проверенному переводу.
            </p>
            <p>Соревнуйтесь с другими участниками, классами и школами.</p>
          </div>
          <section class="card leaderboard-card">
            <div class="filters">
              <label
                >Участники<select
                  v-model="boardScope"
                  @change="safe(loadLeaders)"
                >
                  <option value="global">Все ученики</option>
                  <option value="school">Школы</option>
                  <option value="class">Классы</option>
                </select></label
              ><label
                >Показатель<select
                  v-model="boardMetric"
                  @change="safe(loadLeaders)"
                >
                  <option value="xp">Опыт (XP)</option>
                  <option value="activity">Выполненные задания</option>
                  <option value="vocabulary">Словарный запас</option>
                  <option value="corrections">Исправления</option>
                  <option value="errors">Меньше ошибок</option>
                </select></label
              ><label
                >Период<select
                  v-model="boardPeriod"
                  @change="safe(loadLeaders)"
                >
                  <option value="daily">Сегодня</option>
                  <option value="weekly">Эта неделя</option>
                  <option value="monthly">Этот месяц</option>
                  <option value="yearly">Этот год</option>
                  <option value="all">За всё время</option>
                </select></label
              ><button class="icon-btn" @click="safe(loadLeaders)">
                <RefreshCw :size="18" />
              </button>
            </div>
            <div v-if="leaders.length" class="leader-list">
              <div
                v-for="entry in leaders"
                :key="entry.entityId"
                class="leader-row"
                :class="{ 'self-row': entry.entityId === user?.id }"
              >
                <div class="rank" :class="{ 'top-rank': entry.rank < 4 }">
                  {{ entry.rank }}
                </div>
                <div class="leader-avatar">
                  {{ entry.displayName.charAt(0) }}
                </div>
                <div class="leader-name">
                  {{ entry.displayName }}
                  <span v-if="entry.entityId === user?.id">(вы)</span>
                </div>
                <div class="leader-score">
                  <Star :size="16" /> {{ entry.score }}
                  {{
                    boardMetric === "xp"
                      ? "XP"
                      : boardMetric === "vocabulary"
                        ? "слов"
                        : ""
                  }}
                </div>
              </div>
            </div>
            <div v-else class="empty-state">
              <Trophy :size="44" />
              <h3>Рейтинг пока пуст</h3>
              <p>Выполните первое упражнение и появитесь в таблице.</p>
            </div>
          </section></template
        >
        <template v-else-if="tab === 'library'"
          ><div class="page-heading">
            <div class="eyebrow">ОБЩЕЕ НАСЛЕДИЕ</div>
            <h1>Библиотека переводов </h1>
            <p>Общая база эталонных переводов для заданий и других учебных систем. Её можно просматривать и выгружать в JSON или CSV.</p>
          </div>
          <div class="section-head">
            <h3>
              Проверенные переводы
              <span class="small-count">{{ translations.length }}</span>
            </h3>
            <div class="inline-actions">
              <button
                class="btn btn-small btn-outline"
                @click="exportData('csv')"
              >
                <Download :size="17" /> CSV</button
              ><button
                class="btn btn-small btn-outline"
                @click="exportData('json')"
              >
                <Download :size="17" /> JSON
              </button>
            </div>
          </div>
          <label class="form-label library-search">Поиск слов<input v-model="librarySearch" type="search" placeholder="Слово на башкирском, перевод или синоним" @input="searchLibrary" /></label>
          <div v-if="translations.length" class="translation-grid">
            <div
              v-for="item in translations"
              :key="item.id"
              class="card translation-card"
            >
              <div class="translation-card-top">
                <span class="pill pill-green"
                  ><Check :size="13" /> Подтверждено</span
                ><span class="muted">{{ item.source.title }}</span>
              </div>
              <strong>{{ item.textBa }}</strong>
              <div class="translation-divider"></div>
              <p>{{ item.translation }}</p>
              <p v-if="item.synonyms?.length" class="subtext">Синонимы: {{ item.synonyms.join(' · ') }}</p>
              <SynonymManager v-if="isStaff" :fragment-id="item.fragmentId" :language-pair="item.langPair" @changed="synonymsChanged" />
              <div class="translation-card-footer">
                <Users :size="15" /> {{ item.confirmed > 0 ? `${item.confirmed} подтверждений` : "Учебный набор" }}
              </div>
            </div>
          </div>
          <div v-else class="card empty-state">
            <Library :size="47" />
            <h3>{{ librarySearch ? "Ничего не найдено" : "Первые переводы ещё впереди" }}</h3>
            <p>
              Перевод появится здесь после согласования сообществом или утверждения модератором.
            </p>
            <button class="btn btn-primary" @click="navigate('community')">
              Помочь с переводами
            </button>
          </div>
          <section class="card section-card library-source">
            <h3>Источники материалов</h3>
            <div
              v-for="material in materials"
              :key="material.id"
              class="material-row"
            >
              <BookOpen :size="21" />
              <div>
                <strong>{{ material.title }}</strong
                ><span>{{ material.description || "Учебный материал" }}</span>
              </div>
              <span class="pill">{{ material.type }}</span>
            </div>
          </section></template
        >
        <template v-else-if="tab === 'schools'"
          ><div class="page-heading">
            <div class="eyebrow">УЧИМСЯ ВМЕСТЕ</div>
            <h1>Школы и классы </h1>
            <p>
              Объединяем учеников и преподавателей вокруг башкирского языка.
            </p>
          </div>
          <section class="card section-card">
            <div class="section-head">
              <h3>Учебные заведения</h3>
              <form
                v-if="user?.role === 'admin'"
                @submit.prevent="createSchool"
              >
                <input
                  v-model="schoolName"
                  required
                  placeholder="Название школы"
                /><button class="btn btn-outline">Добавить школу</button>
              </form>
              <GraduationCap :size="23" class="green-text" />
            </div>
            <div class="schools-grid">
              <div v-for="s in schools" :key="s.id" class="school-card">
                <div class="school-icon"><School :size="27" /></div>
                <strong>{{ s.name }}</strong
                ><span>Участвует в языковой школе</span>
              </div>
            </div>
          </section>
          <section v-if="isTeacher" class="card section-card">
            <h3>Управление классами</h3>
            <div class="form-row">
              <span v-if="user?.role === 'teacher'">{{ assignedSchoolName }}</span>
              <select v-else v-model="selectedSchool">
                <option value="">Выберите школу</option>
                <option v-for="s in schools" :value="s.id" :key="s.id">
                  {{ s.name }}
                </option></select
              ><input
                v-model="newClassName"
                placeholder="Название класса"
              /><button class="btn btn-primary" :disabled="user?.role === 'teacher' && !user?.schoolId" @click="createClass">
                <Plus :size="17" /> Создать
              </button>
            </div>
            <div v-for="cl in classes" :key="cl.id" class="class-row">
              <div>
                <strong>{{ cl.name }}</strong
                ><span>{{ cl.school }}</span>
              </div>
              <button class="btn btn-small btn-primary" @click="safe(() => manageClass(cl.id))">Ученики</button>
              <button
                class="btn btn-small btn-outline"
                @click="showClass(cl.id)"
              >
                Отчёт
              </button>
            </div>
            <div v-if="managedClass" class="class-details">
              <h4>Ученики класса {{ classes.find(c=>c.id===managedClass)?.name }}</h4>
              <div class="form-row">
                <input
                  v-model="studentToAdd"
                  placeholder="UUID ученика"
                /><button class="btn btn-small btn-primary" @click="addStudent">
                  Добавить
                </button>
              </div>              <form class="stack-form" @submit.prevent="registerClassStudent">
                <h4>Зарегистрировать ученика</h4>
                <input
                  v-model="studentRegistration.displayName"
                  required
                  minlength="2"
                  placeholder="Имя ученика"
                /><input
                  v-model="studentRegistration.email"
                  type="email"
                  autocomplete="email"
                  required
                  placeholder="Почта ученика"
                /><input
                  v-model="studentRegistration.password"
                  type="password"
                  required
                  minlength="8"
                  maxlength="72"
                  placeholder="Начальный пароль"
                /><button class="btn btn-outline">
                  Создать аккаунт в классе
                </button>
              </form>
              <div v-for="student in classStudents" :key="student.userId" class="class-row"><span>{{ student.displayName }}</span><code>{{ student.userId }}</code></div>
            </div>
            <div v-if="classStats" class="class-details">
              <h4>Статистика класса</h4>

              <p>
                Учеников: {{ classStats.studentsCount }} · Активных:
                {{ classStats.activeStudents }} · Выполненных заданий:
                {{ classStats.totalCompletedTasks }}
              </p>
              <div v-for="s in classStudents" :key="s.userId" class="class-row">
                <span>{{ s.displayName }}</span
                ><strong>{{ s.totalXp }} XP</strong>
              </div>

            </div>
          </section>
          <div v-else class="card info-box">
            <Users :size="22" />
            <p>
              Создавать классы и просматривать успеваемость могут преподаватели.
              Роль преподавателя назначает администратор.
            </p>
          </div></template
        >
        <template v-else-if="tab === 'profile'"
          ><div class="page-heading">
            <div class="eyebrow">ЛИЧНЫЙ КАБИНЕТ</div>
            <h1>Мой профиль </h1>
            <p>Всё о вашем языковом путешествии.</p>
          </div>
          <div class="profile-hero card">
            <div class="profile-avatar">
              {{ user?.displayName.charAt(0).toUpperCase() }}
            </div>
            <div class="profile-details">
              <h2>{{ user?.displayName }}</h2>
              <p>{{ user?.email }}</p>
              <p class="uid-line">ID: {{ user?.id }}</p>
              <span class="pill pill-green">{{
                user?.role === "student"
                  ? "Ученик"
                  : user?.role === "teacher"
                    ? "Преподаватель"
                    : user?.role === "admin"
                      ? "Администратор"
                      : "Модератор"
              }}</span>
            </div>
            <div class="profile-level">
              <Crown :size="27" /><strong
                >Уровень {{ progress?.level || 1 }}</strong
              >
            </div>
          </div>
          <div class="stat-grid">
            <div class="metric-card">
              <span class="metric-icon violet"><Star :size="24" /></span>
              <div>
                <strong>{{ progress?.xp || 0 }}</strong
                ><span>Всего XP</span>
              </div>
            </div>
            <div class="metric-card">
              <span class="metric-icon orange"><Flame :size="24" /></span>
              <div>
                <strong>{{ progress?.longestStreak || 0 }}</strong
                ><span>Лучшая серия</span>
              </div>
            </div>
            <div class="metric-card">
              <span class="metric-icon green"><ListChecks :size="24" /></span>
              <div>
                <strong>{{ progress?.completedTasks || 0 }}</strong
                ><span>Заданий выполнено</span>
              </div>
            </div>
          </div>
          <section class="card section-card">
            <h3>Достижения</h3>
            <div class="profile-achievements">
              <div
                v-for="a in achievements"
                :key="a.code"
                class="achievement-item"
                :class="{ locked: !a.unlocked }"
              >
                <div class="award-emoji"><Medal :size="29" /></div>
                <strong>{{ a.name }}</strong>
                <p>{{ a.description }}</p>
                <span>{{ a.unlocked ? "Получено" : "Не открыто" }}</span>
              </div>
            </div>
          </section>
          <section class="card section-card">
            <h3>Моя языковая пара</h3>
            <div class="form-row">
              <select v-model="chosenPair">
                <option
                  v-for="pair in languagePairs"
                  :key="pair.code"
                  :value="pair.code"
                >
                  {{ pair.name }}
                </option></select
              ><button class="btn btn-primary" @click="savePair">
                Сохранить
              </button>
            </div>
          </section>
          <section class="card section-card">
            <h3>Моя школа</h3>
            <p v-if="user?.role !== 'admin'">{{ assignedSchoolName }}. {{ user?.role === 'teacher' ? "Школу назначает администратор." : "Школу и класс назначает преподаватель." }}</p>
            <div v-else class="form-row">
              <select v-model="profileSchool">
                <option value="">Без школы</option>
                <option v-for="s in schools" :key="s.id" :value="s.id">
                  {{ s.name }}
                </option></select
              ><button class="btn btn-primary" @click="updateSchool">
                Сохранить
              </button>
            </div>
          </section>
          <section class="card section-card">
            <div class="section-head">
              <h3>Telegram-бот</h3>
              <Send :size="21" class="green-text" />
            </div>
            <p class="subtext">
              Привяжите Telegram, чтобы получать ежедневные задания прямо в
              мессенджере.
            </p>
            <button class="btn btn-outline" @click="getLink">
              Получить код привязки
            </button>
            <div v-if="linkCode" class="code-box">
              Отправьте боту: <code>/start {{ linkCode }}</code>
              <p>Код действителен 15 минут. Не передавайте его другим людям.</p>
            </div>
          </section></template
        >
        <template v-else-if="tab === 'moderation' && isStaff"
          ><div class="page-heading">
            <div class="eyebrow">УПРАВЛЕНИЕ КОНТЕНТОМ</div>
            <h1>Панель модератора </h1>
            <p>Работа со спорными переводами и учебными материалами.</p>
          </div>
          <section class="card section-card">
            <div class="section-head">
              <h3>Спорные переводы</h3>
              <span class="pill"
                >{{
                  cases.filter((x) => x.status === "open").length
                }}
                открытых</span
              >
            </div>
            <div v-if="!cases.length" class="empty-state compact">
              <ShieldCheck :size="38" />
              <h3>Нет спорных переводов</h3>
              <p>Они появятся, когда участники не смогут прийти к согласию.</p>
            </div>
            <div v-for="mc in cases.filter(c=>c.status === 'open')" :key="mc.id" class="case-row">
              <div>
                <strong>{{ mc.textBa }}</strong
                ><span>{{ mc.langPair }} · {{ mc.status }}</span>
              </div>
              <button
                v-if="mc.status === 'open'"
                class="btn btn-small btn-outline"
                @click="loadCandidates(mc.id)"
              >
                Рассмотреть
              </button>
            </div>
            <div v-if="candidates.length" class="review-box">
              <h4>Выберите правильный перевод</h4>
              <SynonymManager v-if="selectedReviewCase" :key="selectedReviewCase.id" :fragment-id="selectedReviewCase.fragmentId" :language-pair="selectedReviewCase.langPair" @changed="refreshCaseSynonyms" />
              <form class="form-row" @submit.prevent="proposeModeratorTranslation"><input v-model="moderatorTranslation" placeholder="Свой правильный перевод" maxlength="2000" required/><button class="btn btn-outline" :disabled="loading">Добавить вариант</button></form>
              <label v-for="ca in candidates" :key="ca.id" class="candidate"
                ><input
                  v-model="resolveCandidate"
                  type="radio"
                  :value="ca.id"
                /><span>{{ ca.translation }}</span
                ><small>{{ ca.votes }} голосов</small></label
              >
              <button class="btn btn-primary" :disabled="loading || !resolveCandidate" @click="resolve">
                Утвердить перевод
              </button>
            </div>
          </section>
          <div v-if="user?.role === 'admin'" class="two-col">
            <section class="card section-card">
              <h3>Добавить материал</h3>
              <div class="stack-form">
                <input
                  v-model="newMaterial.title"
                  placeholder="Название источника"
                /><select v-model="newMaterial.type">
                  <option value="text">Текст</option>
                  <option value="audio">Аудио</option></select
                ><input
                  v-model="newMaterial.license"
                  placeholder="Лицензия / разрешение"
                /><textarea
                  v-model="newMaterial.description"
                  placeholder="Описание источника"
                  rows="3"
                ></textarea
                ><button class="btn btn-primary" @click="createMaterial">
                  Создать материал
                </button>
              </div>
            </section>
            <section class="card section-card">
              <h3>Добавить фрагмент</h3>
              <div class="stack-form">
                <select v-model="newFragment.materialId">
                  <option value="">Выберите материал</option>
                  <option v-for="m in materials" :key="m.id" :value="m.id">
                    {{ m.title }}
                  </option></select
                ><input
                  v-model="newFragment.sourceLang"
                  maxlength="3"
                  placeholder="Код языка исходного текста (ba, ru, en...)"
                /><textarea
                  v-model="newFragment.textBa"
                  placeholder="Исходный текст фрагмента"
                  rows="3"
                ></textarea
                ><input
                  v-model="newFragment.chapter"
                  placeholder="Глава или раздел"
                /><button class="btn btn-primary" @click="createFragment">
                  Сохранить фрагмент</button
                ><template v-if="createdFragmentId"
                  ><div class="translation-label">
                    ИСХОДНЫЙ ВАРИАНТ ПЕРЕВОДА
                  </div>
                  <select v-model="seedPair">
                    <option
                      v-for="pair in languagePairs.filter(
                        (p) => p.sourceLang === createdFragmentSource,
                      )"
                      :key="pair.code"
                      :value="pair.code"
                    >
                      {{ pair.name }}
                    </option></select
                  ><input
                    v-model="seedTranslation"
                    placeholder="Предложенный перевод на выбранный язык"
                  /><button
                    class="btn btn-outline"
                    @click="createSeedTranslation"
                  >
                    Добавить перевод
                  </button></template
                >
              </div>
            </section>
          </div>
          <AudioImport
            v-if="user?.role === 'admin'"
            @imported="loadLiteratureDrafts"
          />
          <section
            v-if="user?.role === 'admin'"
            class="card section-card literature-admin"
          >
            <h3> Загрузка исходных текстов</h3>

            <div class="form-row">
              <input
                v-model="literatureMeta.title"
                placeholder="Название исходного текста"
                maxlength="200"
              /><input
                v-model="literatureMeta.author"
                placeholder="Автор"
                maxlength="200"
              />
            </div>
            <div class="form-row">
              <label
                >Язык оригинала
                <input
                  v-model="literatureMeta.sourceLang"
                  maxlength="3"
                  placeholder="ba" /></label
              >
            </div>
            <textarea
              v-model="literatureMeta.copyrightNote"
              rows="2"
              placeholder="Информация о правах и источнике (необязательно)"
              maxlength="500"
            ></textarea>
            <div class="form-row">
              <label
                >Тип фрагмента
                <select v-model="literatureSegmentMode">
                  <option value="sentence">Предложения</option>
                  <option value="paragraph">Абзацы</option>
                </select></label
              >
            </div>
            <div class="form-row">
              <label class="rights-label"
                ><input v-model="literatureRightsConfirmed" type="checkbox" />
                Подтверждаю, что имею право использовать и обрабатывать этот
                текст, включая передачу фрагментов внешнему ИИ-сервису.</label
              >
            </div>
            <div class="form-row">
              <label
                >TXT-файл (UTF-8, до 1 МБ)
                <input
                  type="file"
                  accept=".txt,text/plain"
                  @change="onLiteratureFile"
              /></label>
            </div>
            <textarea
              v-if="!literatureFile"
              v-model="literatureText"
              rows="5"
              placeholder="Или вставьте исходный текст..."
            ></textarea>
            <button
              class="btn btn-primary"
              :disabled="
                loading ||
                !literatureMeta.title ||
                (!literatureFile && !literatureText.trim()) ||
                !literatureRightsConfirmed
              "
              @click="uploadLiterature"
            >
              <Plus :size="17" /> Импортировать и нарезать текст
            </button>
          </section>
          <section v-if="user?.role === 'admin'" class="card section-card drafts-panel">
            <div class="section-head">
              <h3>Черновики на проверке ({{ literatureDrafts.length }})</h3>
              <button
                class="btn btn-small btn-outline"
                @click="safe(loadLiteratureDrafts)"
              >
                <RefreshCw :size="16" /> Обновить
              </button>
            </div>
            <div class="form-row">
              <label
                >Направление для генерации
                <select
                  v-model="literaturePair"
                  :disabled="!!literatureBusy"
                  @change="safe(loadLiteratureDrafts)"
                >
                  <option
                    v-for="pair in languagePairs"
                    :key="pair.code"
                    :value="pair.code"
                  >
                    {{ pair.name }}
                  </option>
                </select></label
              >
            </div>

            <label class="form-label">Поиск в черновиках<input v-model="draftsSearch" type="search" placeholder="Слово, перевод или название источника" @input="searchDrafts" /></label>
            <div class="drafts-scroll" role="region" aria-label="Список черновиков" tabindex="0">
            <p v-if="!literatureDrafts.length" class="subtext">{{ draftsSearch ? "Ничего не найдено" : "Черновиков нет" }}</p>
            <article v-for="fragment in literatureDrafts" :key="fragment.id" class="literature-draft">
              <strong>{{ fragment.text }}</strong>
              <p class="subtext">{{ fragment.title }} · {{ fragment.sourceLang }}</p>
              <div v-if="literatureAIResults[fragment.id]" class="stack-form draft-proposals">
                <label>Потенциальный перевод 1<textarea v-model="literatureAIResults[fragment.id]!.first" maxlength="2000" /></label>
                <label>Потенциальный перевод 2<textarea v-model="literatureAIResults[fragment.id]!.second" maxlength="2000" /></label>
              </div>
              <div class="inline-actions draft-actions">
                <button class="btn btn-small btn-outline" :disabled="!!literatureBusy || loading" @click="generateLiterature(fragment.id)">{{ literatureBusy === fragment.id ? "Генерируются переводы…" : "Предложить переводы ИИ" }}</button>
                <button class="btn btn-small btn-outline" :disabled="!!literatureBusy || loading" @click="saveLiteratureTranslations(fragment.id)">Сохранить варианты</button>
                <button class="btn btn-small btn-primary" :disabled="!!literatureBusy || loading || !literatureAIResults[fragment.id]?.first.trim() || !literatureAIResults[fragment.id]?.second.trim()" @click="moderateLiterature(fragment.id,'publish')">Опубликовать</button>
                <button class="btn btn-small btn-outline" :disabled="!!literatureBusy || loading" @click="moderateLiterature(fragment.id,'reject')">Отклонить</button>
              </div>
            </article>
            </div>
          </section>
          <section v-if="user?.role === 'admin'" class="card section-card">
            <h3>Управление языковыми парами</h3>

            <div class="form-row">
              <input
                v-model="newPair.sourceLang"
                maxlength="3"
                placeholder="Код исходного языка (ba)"
              /><input
                v-model="newPair.targetLang"
                maxlength="3"
                placeholder="Код языка перевода (en)"
              /><input
                v-model="newPair.name"
                placeholder="Название (Башкирский → Английский)"
              /><button class="btn btn-primary" @click="createLanguagePair">
                <Plus :size="17" /> Добавить
              </button>
            </div>
            <div
              v-for="pair in allLanguagePairs"
              :key="pair.code"
              class="class-row"
            >
              <div>
                <strong>{{ pair.name }}</strong
                ><span
                  >{{ pair.code }} ·
                  {{ pair.active ? "Активна" : "Отключена" }}</span
                >
              </div>
              <div class="inline-actions">
                <button
                  class="btn btn-small btn-outline"
                  @click="updatePairName(pair)"
                >
                  Переименовать</button
                ><button
                  class="btn btn-small btn-outline"
                  @click="togglePair(pair)"
                >
                  {{ pair.active ? "Отключить" : "Включить" }}
                </button>
              </div>
            </div>
          </section>
          <section v-if="user?.role === 'admin'" class="card section-card">
            <h3>Назначить школу преподавателю</h3>
            <p class="subtext">Сначала назначьте пользователю роль преподавателя, затем укажите его ID и школу. Преподаватель сможет создавать классы только в этой школе.</p>
            <form class="form-row" @submit.prevent="assignTeacherSchool">
              <input v-model="teacherToAssign" placeholder="ID преподавателя" required />
              <select v-model="teacherSchool" required><option value="">Школа преподавателя</option><option v-for="s in schools" :key="s.id" :value="s.id">{{ s.name }}</option></select>
              <button class="btn btn-primary" :disabled="loading">Назначить школу</button>
            </form>
            <h3>Роли пользователей</h3>
            <p class="subtext">
              Назначьте роль по UUID из профиля пользователя.
            </p>
            <div class="form-row">
              <input
                v-model="newRoleUserId"
                placeholder="UUID пользователя"
              /><select v-model="newRole">
                <option value="student">Ученик</option>
                <option value="teacher">Преподаватель</option>
                <option value="moderator">Модератор</option>
                <option value="admin">Администратор</option></select
              ><button class="btn btn-primary" @click="changeRole">
                Назначить
              </button>
            </div>
          </section></template
        >
      </main>
      <footer class="footer">
         2026 ТелемКүпер · Башкирская языковая школа
        <span>Сохраняем язык вместе </span>
      </footer>
    </div>
    <div v-if="toast" class="toast">
      <Sparkles :size="20" /> {{ toast }}
      <button @click="toast = ''" aria-label="Закрыть"><X :size="16" /></button>
    </div>
  </div>
</template>
