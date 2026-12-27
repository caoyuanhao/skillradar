import { useEffect, useRef, useState } from "react";
import { Link, useLocation, useParams } from "react-router";
import {
  type Language,
  type ProblemDetail,
  STARTERS,
  type Submission,
  type SubmissionDetail,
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

function loadDraft(slug: string, lang: Language) {
  return localStorage.getItem(draftKey(slug, lang)) ?? STARTERS[lang];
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

function Result({ id }: { id: number }) {
  const q = useSubmission(id);
  const s = q.data;
  if (!s)
    return q.isError ? (
      <p className="error small">{q.error.message}</p>
    ) : (
      <Loading what="result" />
    );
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
      {s.compileOutput && <pre className="console">{s.compileOutput}</pre>}
      {s.message && s.verdict === "SE" && (
        <p className="muted small">{s.message}</p>
      )}
      {s.results && <TestList results={s.results} />}
    </div>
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
        <li key={t.id} className={t.verdict === "AC" ? "ok" : "bad"}>
          <span className="tests-id">
            #{t.id}
            {t.sample && " (sample)"}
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
  const [lang, setLang] = useState<Language>(
    () => (localStorage.getItem(LANG_KEY) as Language) || "cpp",
  );
  const [code, setCode] = useState(() => loadDraft(p.slug, lang));
  const [active, setActive] = useState<number | null>(
    p.recentSubmissions[0]?.id ?? null,
  );
  const submit = useSubmit();
  useSubmissionPush();

  useEffect(() => {
    const t = setTimeout(() => {
      if (code === STARTERS[lang])
        localStorage.removeItem(draftKey(p.slug, lang));
      else localStorage.setItem(draftKey(p.slug, lang), code);
    }, 400);
    return () => clearTimeout(t);
  }, [code, lang, p.slug]);

  const switchLang = (l: Language) => {
    localStorage.setItem(LANG_KEY, l);
    setLang(l);
    setCode(loadDraft(p.slug, l));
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
                  setCode(STARTERS[lang]);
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
            {limit && `Time limit ${limit.timeLimit}. `}Read standard input,
            write standard output.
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
          <Result id={active} />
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
              ` · ${p.timeLimitMs} ms (C++) · ${p.memoryLimitMb} MB`}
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
            <p className="muted small">
              Judged on {p.samples.length} sample and {p.hiddenTests} hidden
              tests.
            </p>
          </Card>
          <Workspace key={p.slug} p={p} />
        </div>
      )}
    </>
  );
}
