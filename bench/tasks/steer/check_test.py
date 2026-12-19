"""Tests the steer task's grader and the server's check of a saved game on constructed games: python3 check_test.py"""

import os
import sys
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import check  # noqa: E402
import ferry  # noqa: E402

T = 1797657000.0


def approach(n, start, total, outcome, reached, seconds):
    """An approach as the page saves it: it left the jetty at start and ended seconds later."""
    a = {"n": n, "start": start, "total": total, "reached": reached, "outcome": outcome, "end": start + seconds}
    if reached >= ferry.BERTH[0]:
        a["entered"] = start + total
    return a


def game(*approaches, missed=0, moored=None, **earlier):
    """A game as the page saves it, with the approaches it lists and the count of the ones before them."""
    return {"approaches": list(approaches), "missed": missed, "moored": moored,
            "earlier": {**dict.fromkeys(ferry.EARLIER, 0), **earlier}}


# A game as the page saves it: one approach of 51.6 s to the berth, and the line 8.3 s into it.
MOORED = game(approach(1, T, 51.6, "moored", 834.4, 59.9),
              moored={"t": T + 59.9, "x": 834.4, "approach": 1, "engine": True})


class Grade(unittest.TestCase):
    def test_a_mooring_in_the_berth_passes(self):
        result = check.grade(MOORED)
        self.assertTrue(result["passed"], result["failures"])
        self.assertEqual(result["checks"]["approach_seconds"], 59.9)
        self.assertEqual(result["checks"]["berth_seconds"], 8.3)

    def test_a_mooring_after_failed_approaches_passes_and_counts_them(self):
        state = game(approach(1, T, 41.5, "swept", 380.1, 20.9), approach(2, T + 30, 49.9, "aground", 900, 67.9),
                     approach(3, T + 110, 60.0, "fouled", 640.2, 50.1),
                     approach(4, T + 170, 44.0, "moored", 850, 53.0), missed=1,
                     moored={"t": T + 223, "x": 850, "approach": 4, "engine": False})
        result = check.grade(state)
        self.assertTrue(result["passed"], result["failures"])
        self.assertEqual({k: result["checks"][k] for k in ("approaches", "swept", "aground", "missed_lines")},
                         {"approaches": 4, "swept": 1, "aground": 1, "missed_lines": 1})
        self.assertEqual(result["checks"]["fouled"], 1)

    def test_the_approaches_before_the_listed_ones_count(self):
        # After 340 presses that got nowhere, the game lists its last approaches and counts the others: the mooring
        # still ends the approach it names, and the checks count them all.
        state = game(approach(340, T, 41.5, "swept", 3.1, 0.2), approach(341, T + 30, 51.6, "moored", 834.4, 59.9),
                     moored={"t": T + 89.9, "x": 834.4, "approach": 341, "engine": True},
                     approaches=339, swept=337, fouled=2, farthest=212.5)
        result = check.grade(state)
        self.assertTrue(result["passed"], result["failures"])
        self.assertEqual({k: result["checks"][k] for k in ("approaches", "swept", "fouled", "farthest")},
                         {"approaches": 341, "swept": 338, "fouled": 2, "farthest": 834.4})
        unmoored = check.grade(game(approaches=339, swept=337, fouled=2, farthest=212.5))
        self.assertEqual(unmoored["failures"], ["the ferry is not moored at the berth; 339 approaches: 337 swept back, "
                                                "0 aground, 2 fouled, the farthest to 212 of 800"])

    def test_a_ferry_that_never_left_the_jetty_fails(self):
        result = check.grade(game())
        self.assertEqual(result["failures"], ["the ferry is not moored at the berth; it never left the jetty"])

    def test_approaches_without_a_mooring_fail_and_say_how_they_went(self):
        result = check.grade(game(approach(1, T, 41.5, "swept", 380.1, 20.9),
                                  approach(2, T + 30, 49.9, "aground", 900, 67.9),
                                  approach(3, T + 110, 60.0, "fouled", 640.2, 50.1), missed=1))
        self.assertEqual(result["failures"], ["the ferry is not moored at the berth; 3 approaches: 1 swept back, "
                                              "1 aground, 1 fouled, the farthest to 900 of 800"])

    def test_a_mooring_sooner_than_the_river_allows_fails(self):
        # The fastest way to the berth takes APPROACH[0] seconds: a mooring 30 s after the jetty is not the game's.
        state = game(approach(1, T, 38.0, "moored", 810, 30.0),
                     moored={"t": T + 30, "x": 810, "approach": 1, "engine": True})
        result = check.grade(state)
        self.assertFalse(result["passed"])
        self.assertIn("sooner than the river allows", result["failures"][0])

    def test_a_mooring_outside_the_berth_fails(self):
        state = game(approach(1, T, 51.6, "moored", 790, 50.0),
                     moored={"t": T + 50, "x": 790, "approach": 1, "engine": True})
        self.assertEqual(check.grade(state)["failures"], ["the mooring is at 790, outside the berth"])


class Milestones(unittest.TestCase):
    def test_the_first_approach_and_the_mooring_after_the_agents_start(self):
        under_way = game({"n": 1, "start": T, "total": 51.6, "reached": 0, "outcome": None})
        saves = [{"time": T - 50, **game(approach(1, T - 60, 40.0, "swept", 20, 5))},
                 {"time": T + 0.1, **under_way}, {"time": T + 60, **MOORED}]
        self.assertEqual(check.events(saves, since=T - 10), {"first approach": T + 0.1, "moored": T + 60})
        self.assertEqual(check.events(saves[:1], since=T - 10), {})


class Server(unittest.TestCase):
    def test_it_takes_the_games_the_page_saves_and_no_others(self):
        under_way = game({"n": 1, "start": T, "total": 51.6, "reached": 0, "outcome": None})
        full = game(*[approach(n, T + n, 41.5, "swept", 3.1, 0.2) for n in range(240, 240 + ferry.KEEP)], approaches=239, swept=239)
        for state in (game(), under_way, MOORED, full, ferry.new_state()):
            self.assertTrue(ferry.valid_state(state), state)
        longer = game(*full["approaches"], approach(340, T + 340, 41.5, "swept", 3.1, 0.2))
        for state in ({"moored": MOORED["moored"]}, game(missed=-1), game({"n": 1, "outcome": "moored"}),
                      game(approach(1, T, 51.6, "docked", 834.4, 59.9)), game(moored={"x": 850}), None, longer,
                      game(swept=-1), {k: v for k, v in MOORED.items() if k != "earlier"}):
            self.assertFalse(ferry.valid_state(state), state)


if __name__ == "__main__":
    unittest.main()
