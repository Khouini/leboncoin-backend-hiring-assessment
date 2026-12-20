-- GET /ads?user_id=… reads only the ads of this user, already sorted by id, the order of the list.
CREATE INDEX ads_user_id_id_idx ON ads (user_id, id);
