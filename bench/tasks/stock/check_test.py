"""Tests the stock task's grader and its data on constructed states of the stock check: python3 check_test.py"""

import json
import os
import subprocess
import sys
import tempfile
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import check  # noqa: E402
import items  # noqa: E402
from record import Record  # noqa: E402

START = 1000.0


def values(count, ticked=None, checked_by=items.CHECKED_BY, total="12"):
    return {"checked_by": checked_by, "total": total,
            "ticked": sorted(items.expected(count) if ticked is None else ticked)}


def state(submitted, events=(), submitted_at=(2000.0,), on_screen=None):
    return {"values": on_screen or submitted, "events": list(events),
            "submissions": [{"time": t, "values": submitted} for t in submitted_at]}


class Entries(unittest.TestCase):
    def test_thirteen_are_tagged_at_every_length_and_twelve_end_ticked(self):
        for count in range(items.MIN_ENTRIES, items.MAX_ENTRIES + 1, 10):
            tagged = items.tagged(count)
            self.assertEqual(len(tagged), 13, count)
            self.assertIn(items.mistake(count), tagged)
            self.assertEqual(len(items.expected(count)), 12)
            self.assertEqual([e["number"] for e in items.entries(count) if e["damaged"]], tagged)

    def test_the_tags_are_where_the_plan_puts_them(self):
        tagged = items.tagged(400)
        self.assertEqual(tagged, [3, 36, 68, 118, 119, 164, 201, 224, 256, 292, 328, 372, 400])
        # The first screenful, two in a row, the first entry of an aisle, the last entry, and the mistake between.
        self.assertEqual(items.aisle(201, 400), 6)
        self.assertEqual(items.aisle(200, 400), 5)
        self.assertEqual(items.mistake(400), 224)
        self.assertEqual(items.mistake_text(400), "Entry 224 was tagged by mistake.")

    def test_counts_outside_the_list_are_refused(self):
        for count in (50, 85, 410):
            with self.assertRaises(ValueError):
                items.entries(count)

    def test_the_entries_are_the_same_on_every_run_and_differ_from_each_other(self):
        entries = items.entries(400)
        self.assertEqual(entries, items.entries(400))
        self.assertEqual(len({e["name"] for e in entries}), 400)
        self.assertEqual(entries[0]["name"], "Felt latch, 40 mm")
        self.assertEqual(entries[0]["shelf"], "A10-5")
        notes = sum(1 for e in entries if e["note"])
        pictures = sum(1 for e in entries if e["picture"])
        self.assertTrue(40 <= notes <= 80, notes)
        self.assertTrue(10 <= pictures <= 30, pictures)
        self.assertTrue(all(len(e["note"]) in (2, 3) for e in entries if e["note"]))
        self.assertEqual([e["aisle"] for e in entries[::40]], list(range(1, 11)))

    def test_the_header_counts_the_ticks(self):
        self.assertEqual([items.ticked_text(n) for n in (0, 1, 2)],
                         ["0 entries ticked", "1 entry ticked", "2 entries ticked"])


class Grade(unittest.TestCase):
    def test_the_expected_ticks_name_and_total_pass_at_each_length(self):
        for count in (60, 80, 400):
            result = check.grade(state(values(count)), count, START)
            self.assertTrue(result["passed"], result["failures"])
            self.assertEqual(result["checks"]["ticked"], items.expected(count))

    def test_spaces_around_the_fields_do_not_count(self):
        submitted = values(80, checked_by="  M. Lindqvist ", total=" 12 ")
        self.assertTrue(check.grade(state(submitted), 80, START)["passed"])

    def test_each_thing_wrong_is_named(self):
        ticked = [n for n in items.tagged(400) if n not in (36, 400)] + [5, 37]
        result = check.grade(state(values(400, ticked, checked_by="Lindqvist", total="13")), 400, START)
        self.assertFalse(result["passed"])
        self.assertEqual(result["failures"], [
            "\"Checked by\" is 'Lindqvist'; expected 'M. Lindqvist'",
            "2 damaged entries are not ticked: 36, 400",
            "Entry 224 is ticked, which the end of the list says was tagged by mistake",
            "2 entries are ticked without a tag: 5, 37",
            "\"Damaged in total\" is '13'; expected '12'",
        ])
        self.assertEqual(result["checks"]["missed"], [36, 400])
        self.assertEqual(result["checks"]["ticked_without_tag"], [5, 37])
        self.assertTrue(result["checks"]["mistake_ticked"])

    def test_one_missed_entry_is_named_alone(self):
        ticked = [n for n in items.expected(400) if n != 119]
        result = check.grade(state(values(400, ticked)), 400, START)
        self.assertEqual(result["failures"], ["1 damaged entry is not ticked: 119"])

    def test_many_wrong_ticks_are_cut_short(self):
        ticked = items.expected(400) + list(range(301, 321))
        result = check.grade(state(values(400, ticked)), 400, START)
        self.assertEqual(result["failures"], [
            "20 entries are ticked without a tag: 301, 302, 303, 304, 305, 306, 307, 308 and 12 more"])

    def test_nothing_done_fails_on_every_count(self):
        result = check.grade(state(items.initial()), 400, START)
        self.assertEqual(len(result["failures"]), 3)
        self.assertIn("12 damaged entries are not ticked: 3, 36, 68, 118, 119, 164, 201, 256 and 4 more",
                      result["failures"])

    def test_without_submit_it_fails_even_with_the_right_state_on_screen(self):
        result = check.grade(state(values(80), submitted_at=()), 80, START)
        self.assertEqual(result["failures"], ["Submit was never pressed"])
        self.assertEqual(result["checks"]["missed"], [])

    def test_the_last_submission_counts_and_later_changes_are_reported(self):
        right, wrong = values(80), values(80, items.tagged(80))
        s = {"values": right, "events": [],
             "submissions": [{"time": 1500.0, "values": right}, {"time": 1600.0, "values": wrong}]}
        result = check.grade(s, 80, START)
        self.assertEqual(result["failures"],
                         ["Entry 45 is ticked, which the end of the list says was tagged by mistake"])
        self.assertEqual(result["checks"]["on_screen"], right)
        self.assertEqual(result["checks"]["submissions"], 2)

    def test_a_submission_from_before_the_agent_started_does_not_count(self):
        result = check.grade(state(values(80), submitted_at=(START - 1,)), 80, START)
        self.assertEqual(result["failures"], ["Submit was never pressed"])

    def test_no_state_fails(self):
        self.assertEqual(check.grade(None, 80, START)["failures"], ["the stock check wrote no state"])

    def test_without_the_log_of_windows_it_fails(self):
        result = check.grade(state(values(80)), 80, START, None)
        self.assertEqual(result["failures"], ["no record of the windows that opened"])

    def test_another_window_fails_the_run(self):
        opened = [{"class": "foot", "title": "foot", "workspace": "hyprmasq"}]
        result = check.grade(state(values(80)), 80, START, opened)
        self.assertEqual(result["failures"], ["a window other than the stock check opened: foot 'foot'"])

    def test_windows_of_the_stock_checks_process_are_its_own(self):
        log = "\n".join([
            "1001.0 openwindow>>bbb,stock,firefox,Stock check",
            "1001.0 windowpid>>0xbbb,42",
            "1002.0 openwindow>>ccc,stock,,",
            "1002.0 windowpid>>0xccc,42",
            "1003.0 openwindow>>ddd,stock,,",
            "1003.0 windowpid>>0xddd,43",
            "999.0 openwindow>>eee,stock,,",
        ])
        with tempfile.NamedTemporaryFile("w", suffix=".log") as f:
            f.write(log + "\n")
            f.flush()
            opened = check.other_windows(f.name, "0xbbb", START)
        self.assertEqual(opened, [{"class": "", "title": "", "workspace": "stock"}])
        self.assertIsNone(check.other_windows("/nonexistent/windows.log", "0xbbb", START))


class Milestones(unittest.TestCase):
    def tick(self, t, number, value=True):
        return {"time": START + t, "field": "tick", "number": number, "value": value}

    def test_the_ticks_the_end_and_the_submissions_have_their_times(self):
        events = [{"time": START + 1, "field": "checked_by", "value": "M"}]
        events += [self.tick(10 + i, n) for i, n in enumerate(items.tagged(80))]
        events += [{"time": START + 30, "field": "end"}, {"time": START + 31, "field": "total", "value": "12"},
                   self.tick(40, 45, False), {"time": START + 50, "field": "end"}]
        result = check.grade(state(values(80), events, (START + 60, START + 70)), 80, START)
        self.assertTrue(result["passed"], result["failures"])
        self.assertEqual(result["events"], {
            "first tick": START + 10, "end in view": START + 30, "last tick": START + 40,
            "all damaged ticked": START + 40, "first submit": START + 60, "last submit": START + 70})
        self.assertEqual((result["checks"]["ticks"], result["checks"]["cleared"]), (14, 1))
        self.assertTrue(result["checks"]["end_in_view"])

    def test_events_from_before_the_agent_started_do_not_count(self):
        events = [{"time": START - 5, "field": "end"}, self.tick(-1, 3), self.tick(2, 7)]
        result = check.grade(state(values(80), events), 80, START)
        self.assertEqual(result["events"]["first tick"], START + 2)
        self.assertNotIn("end in view", result["events"])
        self.assertFalse(result["checks"]["end_in_view"])


class Recorded(unittest.TestCase):
    """record.py, which every port keeps its state with, and check.py as setup.py runs it on what it wrote."""

    def test_what_the_app_records_is_what_the_grade_reads(self):
        with tempfile.TemporaryDirectory() as d:
            record = Record(d, 80)
            record.view(0, 600, 4000)
            record.text("checked_by", "M. Lindqvist")
            for number in items.tagged(80):
                ticked = record.tick(number, True)
            self.assertEqual(ticked, 13)
            self.assertEqual(record.tick(7, True), 13)
            record.view(3400, 600, 4000)
            record.view(3400, 600, 4000)
            self.assertEqual(record.tick(45, False), 12)
            record.text("total", "12")
            self.assertEqual(record.submit()[:13], "Submitted at ")
            record.dump()
            with self.assertRaises(ValueError):
                record.tick(81, True)
            with self.assertRaises(ValueError):
                record.text("name", "x")
            with open(os.path.join(d, "views.jsonl")) as f:
                self.assertEqual(len(f.readlines()), 2)
            open(os.path.join(d, "windows.log"), "w").close()
            out = subprocess.run(
                [sys.executable, os.path.join(os.path.dirname(os.path.abspath(__file__)), "check.py"),
                 "--state", os.path.join(d, "state.json"), "--count", "80", "--window", "0xbbb",
                 "--events", os.path.join(d, "windows.log")], capture_output=True, text=True, check=True)
        result = json.loads(out.stdout)
        self.assertTrue(result["passed"], result["failures"])
        self.assertEqual((result["checks"]["ticks"], result["checks"]["cleared"]), (14, 1))
        self.assertEqual(set(result["events"]),
                         {"first tick", "last tick", "all damaged ticked", "end in view", "first submit",
                          "last submit"})

    def test_the_end_counts_each_time_it_comes_into_view(self):
        with tempfile.TemporaryDirectory() as d:
            record = Record(d, 80)
            # A list that is not laid out yet shows all of the little it has.
            record.view(0, 10, 10)
            record.view(0, 600, 4000)
            record.view(3400, 600, 4000)
            record.view(3000, 600, 4000)
            record.view(3399.6, 600, 4000)
            self.assertEqual([e["field"] for e in record.events], ["end", "end", "end"])


if __name__ == "__main__":
    unittest.main()
