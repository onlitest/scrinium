-- name: GetSchoolManagement :one
SELECT * FROM school_management WHERE school_id = ?;

-- name: SetSchoolManagement :exec
INSERT INTO school_management (school_id, managed_by, partner_name, partner_tax_code, partner_address, partner_representative, partner_email)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (school_id) DO UPDATE SET
    managed_by = excluded.managed_by,
    partner_name = excluded.partner_name,
    partner_tax_code = excluded.partner_tax_code,
    partner_address = excluded.partner_address,
    partner_representative = excluded.partner_representative,
    partner_email = excluded.partner_email;
