-- +goose Up
-- Dogear now watches videos (PRD 10.1, 10.3). An amount_source can be
-- 'video' as well: said or shown in the video, and not checked yet.
ALTER TABLE ingredients ADD COLUMN amount_quote TEXT NOT NULL DEFAULT '';  -- the words from the video that hold the amount
ALTER TABLE steps ADD COLUMN from_video INTEGER NOT NULL DEFAULT 0;        -- 1: holds a number from the video that nobody checked

-- How far an import is: '' nothing read yet, 'read' source_text is there,
-- 'watch' the AI has read the text, draft holds what it found, and the video
-- comes next, 'watched' the video was seen too.
ALTER TABLE imports ADD COLUMN stage TEXT NOT NULL DEFAULT '';
ALTER TABLE imports ADD COLUMN video TEXT NOT NULL DEFAULT '';             -- file name in the videos folder, while it is needed
ALTER TABLE imports ADD COLUMN uploaded INTEGER NOT NULL DEFAULT 0;        -- 1: a person uploaded the video
-- Since when the AI has had no time for this import. NULL: it has, or it was not asked.
ALTER TABLE imports ADD COLUMN busy_since INTEGER;

-- Posts that waited for this version keep what was read from their text.
UPDATE imports SET stage = 'watch'
WHERE pasted = 0 AND (status = 'needs_video' OR status = 'no_recipe' AND reason = 'not_in_text');
UPDATE imports SET stage = 'read'
WHERE pasted = 0 AND status IN ('queued', 'working') AND source_text <> '';

-- +goose Down
ALTER TABLE imports DROP COLUMN busy_since;
ALTER TABLE imports DROP COLUMN uploaded;
ALTER TABLE imports DROP COLUMN video;
ALTER TABLE imports DROP COLUMN stage;
ALTER TABLE steps DROP COLUMN from_video;
ALTER TABLE ingredients DROP COLUMN amount_quote;
