-- Deleting a problem used to cascade into every user's submissions, review
-- schedule (problem_progress) and mock exam reports. Problems that anyone
-- has used can no longer be deleted; retire them instead: 'retired' hides a
-- problem from the bank, plans and new exams (they all read 'published')
-- while history keeps pointing at it. Test cases still go with the problem.
ALTER TABLE practice.submissions
    DROP CONSTRAINT submissions_problem_id_fkey,
    ADD CONSTRAINT submissions_problem_id_fkey
        FOREIGN KEY (problem_id) REFERENCES practice.problems (id) ON DELETE RESTRICT;

ALTER TABLE practice.problem_progress
    DROP CONSTRAINT problem_progress_problem_id_fkey,
    ADD CONSTRAINT problem_progress_problem_id_fkey
        FOREIGN KEY (problem_id) REFERENCES practice.problems (id) ON DELETE RESTRICT;

ALTER TABLE practice.mock_exam_problems
    DROP CONSTRAINT mock_exam_problems_problem_id_fkey,
    ADD CONSTRAINT mock_exam_problems_problem_id_fkey
        FOREIGN KEY (problem_id) REFERENCES practice.problems (id) ON DELETE RESTRICT;

ALTER TABLE practice.problems
    DROP CONSTRAINT problems_status_check,
    ADD CONSTRAINT problems_status_check CHECK (status IN ('draft', 'published', 'retired'));
