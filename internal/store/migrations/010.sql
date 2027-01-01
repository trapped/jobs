-- Retain provider history and any saved work for earlier placeholder
-- records and invitations to send an unsolicited application.
WITH inactive AS (
 UPDATE openings SET closed=true,rev=rev+1
 WHERE quality=3 AND NOT closed AND source NOT IN ('web','manual') AND (
   title_terms ~ '(^| )(postulacion espontanea|spontanbewerbung(en)?|candidaturas espontaneas|candidatures spontanees|general (submissions?|consideration|inquiries)|candidate pools?|any (role|position)|do not apply)( |$)'
   OR title_terms ~ '^(don ?t see|didn ?t (see|find)|not seeing|can ?t find|no (matching|current|suitable|open) (roles?|positions?|jobs?|openings?)|no vacancies|stay connected|express your interest|we (still )?want to hear from you)( |$)'
   OR title_terms ~ '^(test (job|role|position) ?[0-9]*|dummy (job|posting)|your dream job|other opportunities|open call|job alerts?|all positions|open position|job application)$')
 RETURNING id,rev,listing
)
INSERT INTO revisions(opening,rev,listing) SELECT id,rev,listing FROM inactive;
