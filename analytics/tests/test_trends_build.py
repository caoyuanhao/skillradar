from datetime import UTC, date, datetime, timedelta

from analytics.trends.build import weeks_to_build

WEEKS = [date(2026, 11, 9) + timedelta(days=7 * i) for i in range(7)]  # 11-09 .. 12-21


def test_all_weeks_when_asked_or_after_a_taxonomy_change():
    assert weeks_to_build(WEEKS, 0, False, None) == WEEKS
    assert weeks_to_build(WEEKS, 2, True, None) == WEEKS


def test_only_recent_weeks_when_nothing_older_changed():
    assert weeks_to_build(WEEKS, 2, False, None) == WEEKS[-2:]
    # a change inside the recent weeks adds nothing
    assert weeks_to_build(WEEKS, 2, False, datetime(2026, 12, 15, tzinfo=UTC)) == WEEKS[-2:]


def test_older_weeks_from_the_week_of_the_earliest_change():
    # a job closed today with closed_at = last sighting on Wednesday 12-02
    dirty = datetime(2026, 12, 2, 18, 30, tzinfo=UTC)
    assert weeks_to_build(WEEKS, 2, False, dirty) == WEEKS[3:]  # 11-30 onward
    # a Sunday-night sighting belongs to the week that started that Monday
    assert weeks_to_build(WEEKS, 2, False, datetime(2026, 12, 6, 23, 59, tzinfo=UTC))[0] == date(
        2026, 11, 30
    )
