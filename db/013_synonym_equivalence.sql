-- Semantic equivalence is explicitly approved per fragment and language pair.
CREATE FUNCTION translations_equivalent(fragment uuid,pair text,left_text text,right_text text)
RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT normalize_translation(left_text)=normalize_translation(right_text) OR EXISTS(
  SELECT 1 FROM candidates a JOIN candidates b ON b.fragment_id=a.fragment_id AND b.lang_pair=a.lang_pair
  JOIN candidates ar ON ar.id=COALESCE(a.canonical_id,a.id)
  JOIN candidates br ON br.id=COALESCE(b.canonical_id,b.id)
  WHERE a.fragment_id=fragment AND a.lang_pair=pair
  AND normalize_translation(a.translation)=normalize_translation(left_text)
  AND normalize_translation(b.translation)=normalize_translation(right_text)
  AND (ar.id=br.id OR normalize_translation(ar.translation)=normalize_translation(br.translation))
 )
$$;
CREATE TABLE synonym_merges(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),candidate_id uuid NOT NULL REFERENCES candidates(id),
 canonical_id uuid NOT NULL REFERENCES candidates(id),reviewer_id uuid NOT NULL REFERENCES users(id),created_at timestamptz NOT NULL DEFAULT now()
);
