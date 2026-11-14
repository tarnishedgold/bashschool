-- Existing task achievements retain their meaning; level badges use a separate criterion.
ALTER TABLE achievements ADD COLUMN criterion text NOT NULL DEFAULT 'tasks'
 CHECK(criterion IN ('tasks','level'));
INSERT INTO achievements(code,title,description,threshold,criterion) VALUES
 ('level_2','Новый рубеж','Достичь 2 уровня',2,'level'),
 ('level_3','Уверенный ученик','Достичь 3 уровня',3,'level'),
 ('level_5','Исследователь языка','Достичь 5 уровня',5,'level'),
 ('level_10','Знаток башкирского','Достичь 10 уровня',10,'level'),
 ('level_20','Мастер языка','Достичь 20 уровня',20,'level')
ON CONFLICT(code) DO NOTHING;
