UPDATE membership_invitations mi
SET status = 'cancelled',
    status_updated_at = now(),
    updated_at = now()
WHERE mi.status = 'pending'
  AND mi.expires_at >= now()
  AND NOT EXISTS (
    SELECT 1
    FROM users u
    WHERE u.id = mi.user_id
      AND u.status <> 'not-confirmed'
      AND u.created_at < mi.created_at
  );

--bun:split

DELETE FROM users u
WHERE (u.status = 'not-confirmed' OR u.awaiting_approval)
  AND u.last_login IS NULL
  AND EXISTS (SELECT 1 FROM user_invitations ui WHERE ui.id = u.id)
  AND NOT EXISTS (SELECT 1 FROM namespaces n WHERE n.owner_id = u.id);
