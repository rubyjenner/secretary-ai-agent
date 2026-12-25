-- Co-admins: members the team owner lets into the team's web page.
ALTER TABLE members ADD COLUMN IF NOT EXISTS is_admin boolean NOT NULL DEFAULT false;
