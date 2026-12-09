-- Document library, two layers (partner answer, 8 Dec):
--   central_documents: standard documents the platform team (admin) keeps, links only for now.
--   client_documents:  one client's own library. A row either is the client's OWN link
--                      (title + url set) or a reference to a central document the owner pulled in
--                      (central_id set, title/url read live from the central row).
-- Removing a row from client_documents never touches the central document. Deleting a central
-- document removes the references to it.
-- (The unused placeholder table "documents" from 001 is left alone.)

CREATE TABLE central_documents (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  title       text NOT NULL,
  url         text NOT NULL,
  category    text NOT NULL DEFAULT '',
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE client_documents (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  client_id   uuid NOT NULL REFERENCES clients(id),
  central_id  uuid REFERENCES central_documents(id) ON DELETE CASCADE,
  title       text,
  url         text,
  category    text NOT NULL DEFAULT '',
  created_at  timestamptz NOT NULL DEFAULT now(),
  CHECK ((central_id IS NULL) = (url IS NOT NULL)),
  CHECK ((central_id IS NULL) = (title IS NOT NULL))
);
CREATE INDEX client_documents_client_idx ON client_documents (client_id);
-- A central document can be pulled in once per client.
CREATE UNIQUE INDEX client_documents_central_uniq ON client_documents (client_id, central_id) WHERE central_id IS NOT NULL;
