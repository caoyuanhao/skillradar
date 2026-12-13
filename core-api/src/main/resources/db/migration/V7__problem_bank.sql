-- P5.3: problem bank. Topic tags shared by problems (and later by mastery
-- tracking, P7); a hash of each problem's tests so the seeder only rewrites
-- tests that changed.

CREATE TABLE practice.tags (
    slug TEXT PRIMARY KEY CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    name TEXT NOT NULL,
    sort INT  NOT NULL
);

INSERT INTO practice.tags (slug, name, sort) VALUES
    ('arrays-hashing',      'Arrays & hashing',      10),
    ('two-pointers',        'Two pointers',          20),
    ('sliding-window',      'Sliding window',        30),
    ('prefix-sum',          'Prefix sums',           40),
    ('sorting',             'Sorting',               50),
    ('binary-search',       'Binary search',         60),
    ('stack',               'Stack',                 70),
    ('monotonic-queue',     'Monotonic stack/queue', 80),
    ('linked-list',         'Linked list',           90),
    ('trees',               'Trees',                100),
    ('tries',               'Tries',                110),
    ('heap',                'Heap / priority queue', 120),
    ('intervals',           'Intervals',            130),
    ('greedy',              'Greedy',               140),
    ('backtracking',        'Backtracking',         150),
    ('graphs',              'Graphs',               160),
    ('bfs',                 'BFS',                  170),
    ('dfs',                 'DFS',                  180),
    ('union-find',          'Union-find',           190),
    ('topological-sort',    'Topological sort',     200),
    ('shortest-path',       'Shortest paths',       210),
    ('dynamic-programming', 'Dynamic programming',  220),
    ('strings',             'Strings',              230),
    ('math',                'Math',                 240),
    ('bit-manipulation',    'Bit manipulation',     250),
    ('design',              'Design',               260);

ALTER TABLE practice.problems
    ADD COLUMN tests_hash TEXT,
    -- Where an external problem lives, e.g. "LeetCode 200".
    ADD COLUMN source_label TEXT;

CREATE INDEX problems_tags_idx ON practice.problems USING gin (tags);
