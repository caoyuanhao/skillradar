import { useEffect, useRef, useState } from "react";
import { Link, useLocation, useParams } from "react-router";
import {
  type Language,
  type ProblemDetail,
  STARTERS,
  type Submission,
  type SubmissionDetail,
  type TestResult,
  VERDICTS,
  useProblem,
  useProblemTags,
  useSubmission,
  useSubmissionPush,
  useMarkDone,
  useSubmit,
} from "../api/practice";
import { useAuth } from "../auth/AuthContext";
import { Card, Loading } from "../components/common";
import { ExamBanner } from "../components/ExamClock";
import { Markdown } from "../components/Markdown";
import { DifficultyBadge, GeneratedBadge } from "./ProblemsPage";

// Drafts stay in this browser only, per problem and language.
const draftKey = (slug: string, lang: Language) =>
  `skillradar:draft:${slug}:${lang}`;
const LANG_KEY = "skillradar:language";

function starterFor(p: ProblemDetail, lang: Language) {
  return p.starter ?? STARTERS[lang];
}

function loadDraft(p: ProblemDetail, lang: Language) {
  return localStorage.getItem(draftKey(p.slug, lang)) ?? starterFor(p, lang);
}

/** The language used last, if the problem can be solved in it. */
function firstLanguage(p: ProblemDetail): Language {
  const last = localStorage.getItem(LANG_KEY);
  return (p.languages.find((l) => l.id === last) ?? p.languages[0])?.id ?? "cpp";
}

function verdictClass(v: string | null) {
  return v === "AC" ? "verdict ok" : v ? "verdict bad" : "verdict";
}

function Verdict({ s }: { s: Submission }) {
  if (s.status !== "done")
    return (
      <span className="verdict">
        {s.status === "queued" ? "Queued…" : "Judging…"}
      </span>
    );
  return (
    <span className={verdictClass(s.verdict)}>
      {s.verdict ? VERDICTS[s.verdict] : "—"}
    </span>
  );
}

function Editor({
  value,
  onChange,
  onSubmit,
}: {
  value: string;
  onChange: (v: string) => void;
  onSubmit: () => void;
}) {
  const ref = useRef<HTMLTextAreaElement>(null);
  const onKeyDown = (e: React.KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) {
      e.preventDefault();
      onSubmit();
    } else if (e.key === "Tab" && !e.shiftKey) {
      // Indent instead of leaving the editor (Esc, then Tab, still moves focus on).
      e.preventDefault();
      const el = e.currentTarget;
      const { selectionStart: a, selectionEnd: b } = el;
      onChange(value.slice(0, a) + "    " + value.slice(b));
      requestAnimationFrame(() => ref.current?.setSelectionRange(a + 4, a + 4));
    } else if (e.key === "Escape") {
      e.currentTarget.blur();
    }
  };
  return (
    <textarea
      ref={ref}
      className="code-editor"
      aria-label="Source code"
      spellCheck={false}
      autoCapitalize="off"
      autoComplete="off"
      value={value}
      onChange={(e) => onChange(e.target.value)}
      onKeyDown={onKeyDown}
    />
  );
}

function Result({ id, p }: { id: number; p: ProblemDetail }) {
  const q = useSubmission(id);
  const s = q.data;
  if (!s)
    return q.isError ? (
      <p className="error small">{q.error.message}</p>
    ) : (
      <Loading what="result" />
    );
  const notRun = s.results?.length ? (s.total ?? 0) - s.results.length : 0;
  return (
    <div className="result" aria-live="polite">
      <div className="result-head">
        <Verdict s={s} />
        {s.status === "done" && s.total != null && (
          <span className="muted small">
            {s.passed}/{s.total} tests{s.timeMs != null && ` · ${s.timeMs} ms`}
            {s.memoryKb != null && ` · ${(s.memoryKb / 1024).toFixed(1)} MB`}
          </span>
        )}
      </div>
      {s.results && <Groups p={p} results={s.results} />}
      {s.compileOutput && <pre className="console">{s.compileOutput}</pre>}
      {s.message && s.verdict === "SE" && (
        <p className="muted small">{s.message}</p>
      )}
      {s.results && <TestList results={s.results} />}
      {p.starter != null && notRun > 0 && (
        <p className="muted small">
          {notRun} more {notRun === 1 ? "test was" : "tests were"} not run:
          judging stops when several tests run out of time or memory.
        </p>
      )}
    </div>
  );
}

/**
 * How far a problem in several levels got: "TestLevel2.test_ties" counts for
 * Level2. Only when every test is visible; otherwise the counts would mislead.
 */
function Groups({ p, results }: { p: ProblemDetail; results: TestResult[] }) {
  if (p.hiddenTests > 0 || results.length === 0) return null;
  const passed = new Set(
    results.filter((t) => t.verdict === "AC").map((t) => t.name),
  );
  // From the problem, not from the results: a test that never ran counts too.
  const by = new Map<string, string[]>();
  for (const name of p.visibleTests) {
    const group = name.split(".")[0].replace(/^Test/, "");
    by.set(group, [...(by.get(group) ?? []), name]);
  }
  if (by.size < 2) return null;
  return (
    <p className="small test-groups">
      {[...by].map(([group, names]) => {
        const ok = names.filter((name) => passed.has(name)).length;
        return (
          <span key={group}>
            {group}{" "}
            <strong className={verdictClass(ok === names.length ? "AC" : "WA")}>
              {ok}/{names.length}
            </strong>
          </span>
        );
      })}
    </p>
  );
}

function TestList({
  results,
}: {
  results: NonNullable<SubmissionDetail["results"]>;
}) {
  return (
    <ol className="tests">
      {results.map((t) => (
        <li
          key={t.id}
          className={`${t.verdict === "AC" ? "ok" : "bad"}${t.name ? " named" : ""}`}
        >
          <span className="tests-id">
            {t.name ?? `#${t.id}${t.sample ? " (sample)" : ""}`}
          </span>
          <span>{t.verdict}</span>
          <span className="muted small">
            {t.timeMs} ms · {(t.memoryKb / 1024).toFixed(1)} MB
          </span>
          {t.reason && (
            <span className="muted small tests-wide">{t.reason}</span>
          )}
          {/* Output is only stored for sample tests; hidden tests stay hidden. */}
          {t.output != null && t.verdict !== "AC" && (
            <pre className="console tests-wide" aria-label="Your output">
              {t.output}
            </pre>
          )}
          {t.stderr && (
            <pre className="console tests-wide" aria-label="stderr">
              {t.stderr}
            </pre>
          )}
        </li>
      ))}
    </ol>
  );
}

function Workspace({ p }: { p: ProblemDetail }) {
  const { status: auth } = useAuth();
  const location = useLocation();
  const [lang, setLang] = useState<Language>(() => firstLanguage(p));
  const [code, setCode] = useState(() => loadDraft(p, lang));
  const [active, setActive] = useState<number | null>(
    p.recentSubmissions[0]?.id ?? null,
  );
  const submit = useSubmit();
  useSubmissionPush();

  const starter = starterFor(p, lang);
  useEffect(() => {
    const t = setTimeout(() => {
      if (code === starter) localStorage.removeItem(draftKey(p.slug, lang));
      else localStorage.setItem(draftKey(p.slug, lang), code);
    }, 400);
    return () => clearTimeout(t);
  }, [code, starter, lang, p.slug]);

  const switchLang = (l: Language) => {
    localStorage.setItem(LANG_KEY, l);
    setLang(l);
    setCode(loadDraft(p, l));
  };

  const send = () => {
    if (auth !== "signed-in" || submit.isPending || !code.trim()) return;
    submit.mutate(
      { problemId: p.id, language: lang, source: code },
      { onSuccess: (s) => setActive(s.id) },
    );
  };

  const limit = p.languages.find((l) => l.id === lang);
  return (
    <div className="stack">
      {!p.retired && (
        <Card>
          <div className="editor-bar">
            <label className="field">
              <span className="field-label">Language</span>
              <select
                value={lang}
                onChange={(e) => switchLang(e.target.value as Language)}
              >
                {p.languages.map((l) => (
                  <option key={l.id} value={l.id}>
                    {l.name}
                  </option>
                ))}
              </select>
            </label>
            <span className="grow" />
            <button
              type="button"
              className="ghost small"
              onClick={() => {
                if (confirm("Replace your code with the starter template?"))
                  setCode(starter);
              }}
            >
              Reset
            </button>
            {auth === "signed-in" ? (
              <button
                type="button"
                className="primary"
                disabled={submit.isPending || !code.trim()}
                onClick={send}
                title="Ctrl+Enter"
              >
                {submit.isPending ? "Submitting…" : "Submit"}
              </button>
            ) : (
              <Link to={`/login?next=${encodeURIComponent(location.pathname)}`}>
                Sign in to submit
              </Link>
            )}
          </div>
          <Editor value={code} onChange={setCode} onSubmit={send} />
          <p className="muted small">
            {limit && `Time limit ${limit.timeLimit}. `}
            {p.starter == null
              ? "Read standard input, write standard output."
              : "The tests call this code: keep its names and parameters. What it prints appears below the visible tests."}
            {lang === "java" && " The class must be named Main."} Ctrl+Enter
            submits; Esc leaves the editor.
          </p>
          {submit.isError && (
            <p className="error small" role="alert">
              {submit.error.message}
            </p>
          )}
        </Card>
      )}
      {active != null && (
        <Card title="Result">
          <Result id={active} p={p} />
        </Card>
      )}
      {p.recentSubmissions.length > 0 && (
        <Card title="Your submissions">
          <ul className="plain-list submissions">
            {p.recentSubmissions.map((s) => (
              <li key={s.id} className={s.id === active ? "on" : ""}>
                <button
                  type="button"
                  className="link"
                  onClick={() => setActive(s.id)}
                >
                  #{s.id}
                </button>
                <Verdict s={s} />
                <span className="muted small">
                  {s.language} · {new Date(s.createdAt).toLocaleString()}
                </span>
              </li>
            ))}
          </ul>
        </Card>
      )}
    </div>
  );
}

/** External problems can't be judged here; signed-in users mark them done by hand. */
function MarkDone({ slug, done }: { slug: string; done: boolean }) {
  const { status } = useAuth();
  const mark = useMarkDone();
  if (status !== "signed-in") return null;
  return (
    <p className="small">
      {done ? "Marked done. " : "Solved it there? "}
      <button
        type="button"
        className="small"
        disabled={mark.isPending}
        onClick={() => mark.mutate({ slug, done: !done })}
      >
        {done ? "Undo" : "Mark done"}
      </button>{" "}
      <span className="muted">
        Self-reported: it leaves your study plan but doesn't change your topic
        ratings.
      </span>
    </p>
  );
}

function Tests({ p }: { p: ProblemDetail }) {
  if (p.starter == null)
    return (
      <p className="muted small">
        Judged on {p.samples.length} sample and {p.hiddenTests} hidden tests.
      </p>
    );
  return (
    <details className="small">
      <summary className="muted">
        Judged on {p.visibleTests.length} visible
        {p.hiddenTests > 0 && ` and ${p.hiddenTests} hidden`} tests
      </summary>
      <ul className="test-names">
        {p.visibleTests.map((name) => (
          <li key={name}>{name}</li>
        ))}
      </ul>
    </details>
  );
}

export default function ProblemPage() {
  const { slug = "" } = useParams();
  const q = useProblem(slug);
  const tags = useProblemTags();
  if (q.isPending) return <Loading what="problem" />;
  if (q.isError)
    return (
      <p className="error" role="alert">
        {q.error.message}
      </p>
    );
  const p = q.data;
  return (
    <>
      <header className="page-head">
        <div>
          <p className="small">
            <Link to="/practice">← Practice</Link>
          </p>
          <h1>
            {p.title} {p.origin === "generated" && <GeneratedBadge />}{" "}
            {p.status === "solved" && (
              <span className="badge badge-up">solved</span>
            )}
          </h1>
          <p className="muted">
            <DifficultyBadge d={p.difficulty} /> ·{" "}
            {p.tags
              .map((t) => tags.data?.find((x) => x.slug === t)?.name ?? t)
              .join(", ")}
            {p.timeLimitMs != null &&
              ` · ${p.starter == null ? `${p.timeLimitMs} ms (C++)` : p.languages[0]?.timeLimit} · ${p.memoryLimitMb} MB`}
            {p.companies.length > 0 &&
              ` · reported at ${p.companies.join(", ")}`}
          </p>
        </div>
      </header>
      <ExamBanner problemId={p.id} />
      {p.retired && (
        <div className="card error-box" role="status">
          This problem was retired from the bank. Your past submissions are
          kept; new ones are not accepted.
        </div>
      )}
      {!p.judgeable ? (
        <Card>
          <p>
            This problem is judged on its own site:{" "}
            <a
              href={p.externalUrl ?? "#"}
              target="_blank"
              rel="noreferrer noopener"
            >
              {p.sourceLabel ?? p.externalUrl} ↗
            </a>
          </p>
          {!p.retired && (
            <MarkDone slug={p.slug} done={p.status === "solved"} />
          )}
        </Card>
      ) : (
        <div className="solve">
          <Card className="statement">
            <Markdown source={p.statement ?? ""} />
            {p.samples.map((s, i) => (
              <div key={i} className="sample">
                <h4>Sample {i + 1}</h4>
                <div className="sample-io">
                  <div>
                    <span className="field-label">Input</span>
                    <pre>{s.input}</pre>
                  </div>
                  <div>
                    <span className="field-label">Output</span>
                    <pre>{s.output}</pre>
                  </div>
                </div>
              </div>
            ))}
            <Tests p={p} />
          </Card>
          <Workspace key={p.slug} p={p} />
        </div>
      )}
    </>
  );
}
