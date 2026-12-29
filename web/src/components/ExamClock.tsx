import { useQueryClient } from '@tanstack/react-query'
import { useEffect } from 'react'
import { Link } from 'react-router'
import { type Exam, useActiveExam } from '../api/practice'
import { useAuth } from '../auth/AuthContext'
import { useTimeLeft } from '../lib/useNow'
import { Clock } from './Clock'

/** Time left in an exam; refetches the exams when it reaches zero. */
export function ExamClock({ exam, fetchedAt }: { exam: Exam; fetchedAt: number }) {
  const qc = useQueryClient()
  const active = exam.status === 'active'
  const left = useTimeLeft(exam.remainingSeconds, fetchedAt, active)
  const over = active && left <= 0
  useEffect(() => {
    if (over) void qc.invalidateQueries({ queryKey: ['me', 'exam'] })
  }, [over, qc])
  return <Clock left={left} />
}

/** On a problem page: a strip when the problem is part of the exam in progress. */
export function ExamBanner({ problemId }: { problemId: number }) {
  const { status } = useAuth()
  const q = useActiveExam(status === 'signed-in')
  const exam = q.data
  if (!exam || !exam.problems.some((p) => p.problemId === problemId)) return null
  return (
    <p className="notice exam-banner">
      <strong>Mock exam</strong> · <ExamClock exam={exam} fetchedAt={q.dataUpdatedAt} /> left · submissions here
      count toward it · <Link to="/me/mock">Back to the exam</Link>
    </p>
  )
}
