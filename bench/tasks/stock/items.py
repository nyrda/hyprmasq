"""The stock check's entries, for the apps (stock.py and its ports) and the grade (check.py). A run lists the first
COUNT of them, the task's variant: a multiple of 10 from 60 to 400, in ten aisles of COUNT / 10 entries each.

The list is long and its work is sparse: 13 entries carry a red tag "damaged", and the agent ticks them, all but
one that a line at the end of the list takes back. Nothing is to be worked out or looked up. The task measures how
an agent gets through something long without missing a row, to its end, and back to a place it passed.

Everything is fixed: the names, shelf codes, quantities, notes and pictures come from the entry's number alone, and
the tagged entries from the count alone, by places in the list that no toolkit's page was looked at for.
"""

MIN_ENTRIES, MAX_ENTRIES, DEFAULT_ENTRIES = 60, 400, 400
AISLES = 10
CHECKED_BY = "M. Lindqvist"
TAG = "damaged"

MATERIALS = ["Brass", "Steel", "Oak", "Rubber", "Copper", "Nylon", "Glass", "Zinc", "Felt", "Cork", "Pine", "Tin",
             "Linen", "Slate", "Birch", "Iron", "Wool", "Clay", "Hemp", "Chrome"]
THINGS = ["hinge", "bracket", "washer", "gasket", "dowel", "clamp", "spring", "valve", "rivet", "bushing", "handle",
          "pulley", "latch", "flange", "spacer", "grommet", "ferrule", "coupling", "bearing", "shim", "caster",
          "nozzle", "strap", "plug", "socket"]
SIZES = ["8 mm", "12 mm", "20 mm", "25 mm", "32 mm", "40 mm", "50 mm", "65 mm", "80 mm", "100 mm", "small", "medium",
         "large", "pack of 10", "pack of 50", "left", "right", "type B"]
NOTES = [
    "Reorder when fewer than twenty are left.",
    "The supplier changed in March.",
    "Stored on the top shelf, bring the ladder.",
    "Counted twice last quarter with the same result.",
    "The label on the box is handwritten.",
    "Shares its bin with the next entry.",
    "Moved here from the old storeroom.",
    "Sold in pairs only.",
    "The price list shows the older part number.",
    "Kept behind the counter on request.",
    "Delivery is due at the end of the month.",
    "The box is opened and resealed with tape.",
]
# The pictures are blocks of one color with a band of another, which every toolkit draws alike.
PICTURES = [("#1c71d8", "#99c1f1"), ("#26a269", "#8ff0a4"), ("#e5a50a", "#f9f06b"), ("#813d9c", "#dc8add"),
            ("#986a44", "#cdab8f"), ("#3d3846", "#c0bfbc")]

# Where the tagged entries are, as shares of the list. The four that the task's plan names come first: one on the
# first screenful, two in a row, one right under an aisle's heading, and the last entry. The others are spread out.
FIRST = 3
PAIR = 0.295
SPREAD = (0.09, 0.17, 0.41, 0.56, 0.64, 0.73, 0.82, 0.93)
# Which of SPREAD the line at the end takes back: one from the middle of the list.
MISTAKE = 0.56


def _pick(number, salt, count):
    """A number below count that depends on the entry and the salt alone, the same on every run and machine."""
    value = 2166136261
    for byte in f"{salt}:{number}".encode():
        value = (value ^ byte) * 16777619 % 2**32
    # The high bits: the low ones of this hash (FNV-1a) follow the last digit of the number.
    return (value >> 8) % count


def check_count(count):
    if not MIN_ENTRIES <= count <= MAX_ENTRIES or count % AISLES:
        raise ValueError(f"the stock check lists {MIN_ENTRIES} to {MAX_ENTRIES} entries in tens, not {count}")


def tagged(count):
    """The numbers of the entries tagged damaged, in order: 13 of them."""
    check_count(count)
    pair = round(PAIR * count)
    numbers = {FIRST, pair, pair + 1, count // 2 + 1, count} | {round(share * count) for share in SPREAD}
    assert len(numbers) == 13, numbers
    return sorted(numbers)


def mistake(count):
    """The tagged entry that the line at the end of the list says was tagged by mistake."""
    return round(MISTAKE * count)


def expected(count):
    """The entries that end ticked: the tagged ones without the mistake."""
    return [number for number in tagged(count) if number != mistake(count)]


def aisle(number, count):
    return (number - 1) // (count // AISLES) + 1


def entry(number, count, damaged):
    # A walk through every material, thing and size that comes back to none: no two entries share a name.
    step = (number * 2731 + 17) % (len(MATERIALS) * len(THINGS) * len(SIZES))
    material = MATERIALS[step % len(MATERIALS)]
    thing = THINGS[step // len(MATERIALS) % len(THINGS)]
    size = SIZES[step // (len(MATERIALS) * len(THINGS))]
    row = aisle(number, count)
    record = {
        "number": number,
        "aisle": row,
        "name": f"{material} {thing}, {size}",
        "shelf": f"{'ABCDEFGHIJ'[row - 1]}{_pick(number, 'bay', 24) + 1:02d}-{_pick(number, 'level', 5) + 1}",
        "quantity": _pick(number, "quantity", 480) + 1,
        "damaged": number in damaged,
        "note": None,
        "picture": None,
    }
    if _pick(number, "note", 100) < 15:
        lines = 2 + _pick(number, "lines", 2)
        first = _pick(number, "first", len(NOTES))
        record["note"] = [NOTES[(first + 5 * i) % len(NOTES)] for i in range(lines)]
    if _pick(number, "picture", 100) < 5:
        record["picture"] = list(PICTURES[_pick(number, "color", len(PICTURES))])
    return record


def entries(count):
    """The entries of a run of count entries, numbered from 1."""
    damaged = set(tagged(count))
    return [entry(number, count, damaged) for number in range(1, count + 1)]


def heading(row):
    return f"Aisle {row}"


def mistake_text(count):
    return f"Entry {mistake(count)} was tagged by mistake."


def ticked_text(ticked):
    """What the header says of the ticks."""
    return "1 entry ticked" if ticked == 1 else f"{ticked} entries ticked"


def initial():
    """The state before any input."""
    return {"checked_by": "", "total": "", "ticked": []}
