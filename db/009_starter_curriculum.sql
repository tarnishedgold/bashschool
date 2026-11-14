-- Starter curriculum: elementary lexical facts, with source attribution.
-- No community votes or expert identities are fabricated; confirmed=0.
CREATE TEMP TABLE starter_pairs(ord int,ba text,correct text,incorrect text) ON COMMIT DROP;
INSERT INTO starter_pairs VALUES
 (1,'мәктәп','школа','перерыв'),
 (2,'уҡытыусы','учитель','учёба'),
 (3,'уҡыусы','ученик','учебный год'),
 (4,'эш','работа','четверть'),
 (5,'дәрес','урок','домашнее задание'),
 (6,'мәсьәлә','задача','учебник'),
 (7,'билдә','оценка','книга'),
 (8,'тәнәфес','перерыв','тетрадь'),
 (9,'уҡыу','учёба','карандаш'),
 (10,'уҡыу йылы','учебный год','литература'),
 (11,'сирек','четверть','история'),
 (12,'өй эше','домашнее задание','родной язык'),
 (13,'дәреслек','учебник','каникулы'),
 (14,'китап','книга','школа'),
 (15,'дәфтәр','тетрадь','учитель'),
 (16,'ҡәләм','карандаш','ученик'),
 (17,'әҙәбиәт','литература','работа'),
 (18,'тарих','история','урок'),
 (19,'туған тел','родной язык','задача'),
 (20,'каникулдар','каникулы','оценка');
INSERT INTO materials(title,kind,license,body,source_url)
SELECT 'Начальный курс: школа и учёба','text','Учебные лексические пары; значения: «Интерактивный башкирский», тема «Учеба»',string_agg(ba,E'\n' ORDER BY ord),'https://basic.bashlang.ru/vocabulary/topic/17/' FROM starter_pairs
ON CONFLICT(title) DO NOTHING;
INSERT INTO fragments(material_id,text_ba,source_lang,chapter,start_offset,end_offset,review_status)
SELECT m.id,p.ba,'ba','Школа и учёба',
 COALESCE((SELECT sum(octet_length(prev.ba)+1) FROM starter_pairs prev WHERE prev.ord<p.ord),0),
 COALESCE((SELECT sum(octet_length(prev.ba)+1) FROM starter_pairs prev WHERE prev.ord<p.ord),0)+octet_length(p.ba),'published'
FROM starter_pairs p CROSS JOIN materials m WHERE m.title='Начальный курс: школа и учёба'
AND NOT EXISTS(SELECT 1 FROM fragments f WHERE f.material_id=m.id AND f.text_ba=p.ba);
INSERT INTO candidates(fragment_id,lang_pair,translation,is_seed,is_correct,normalized_text)
SELECT f.id,'ba-ru',v.translation,TRUE,v.correct,normalize_translation(v.translation)
FROM starter_pairs p JOIN fragments f ON f.text_ba=p.ba JOIN materials m ON m.id=f.material_id AND m.title='Начальный курс: школа и учёба'
CROSS JOIN LATERAL (VALUES(p.correct,TRUE),(p.incorrect,FALSE)) v(translation,correct)
ON CONFLICT(fragment_id,lang_pair,translation) DO NOTHING;
-- Approve the starter words and the twelve pre-existing demonstration references.
-- Preserve any prior community or moderator decision.
INSERT INTO translations(fragment_id,lang_pair,translation,confirmed,status)
SELECT c.fragment_id,c.lang_pair,c.translation,0,'confirmed' FROM candidates c
JOIN fragments f ON f.id=c.fragment_id JOIN materials m ON m.id=f.material_id
WHERE m.title IN ('Начальный курс: школа и учёба','Учебные фразы') AND c.lang_pair='ba-ru' AND c.is_correct=TRUE
ON CONFLICT(fragment_id,lang_pair) DO NOTHING;
UPDATE moderation_cases mc SET status='consensus',resolved_at=now()
FROM translations tr WHERE tr.fragment_id=mc.fragment_id AND tr.lang_pair=mc.lang_pair AND tr.status='confirmed' AND mc.status='open';
