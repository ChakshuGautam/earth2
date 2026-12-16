# The Earth-2 Manifesto

Earth-2 is a second planet: invented continents, countries, languages and names, generated from a seed and given away for free.

We build it for three kinds of people:

- **The curious,** who want to see how mountains, rivers and distance split one language into many.
- **Builders,** who need a realistic world to test maps, forms and data systems against, without using anyone's real data.
- **Teams who hold real records,** who need to replace real people and places with fake ones that still behave like the real thing.

This page is what we believe. [CONTRIBUTING.md](CONTRIBUTING.md) is how to act on it.

## What we believe

### 1. Generate it, don't draw it

Every coastline, river, border, word and name comes from an algorithm and a seed, never from a hand-made list or a hard-coded shape. If you want the world to look different, change the rule that makes it. A rule can be explained, tested and improved; a hand-placed mountain can only be argued about.

### 2. The same seed gives the same world, every time

Earth-2 is deterministic. The same settings give the same planet on any machine, in Go or in the browser, today or in five years. Input order, map iteration and thread timing must never change the output. A world that changes under people's feet is useless for testing and impossible to cite.

### 3. It should feel like Earth, and never be Earth

Land, climate, languages and towns should behave the way they do on our planet: rain shadows behind mountains, cities on rivers and coasts, related languages next to each other. But no real person, real address or real place may come out of it. Real-world shapes come in only as structure (how many states, how many wards) and never as content.

### 4. Free for anyone, with nothing to sign up for

The API needs no key and no account. The world files are static and can be downloaded whole. The code is Apache-2.0 and the world data is CC BY 4.0. Anything we add must keep working for someone with no money and no login.

### 5. Measured, not eyeballed

A change that "looks better" also has to pass the checks: land share, latitude limits, language variety, district counts, fragment rates and the determinism tests. When there is a design choice that can be measured, we try both and keep the one the numbers prefer. Screenshots are welcome; they are not proof.

### 6. Portable by design

Anything other systems depend on (the world pack format, the API, the fit pack, the pick functions) is specified in plain text and comes with test vectors, so it can be reimplemented in any language and checked against ours. `scripts/fitpick.py` exists to prove that.

### 7. Stable contracts, free internals

Change the inside freely. Change the outside carefully. A change to a published file format, API field or pick function needs a version bump and a note, because somebody's pipeline relies on it.

### 8. Plain words

Docs, names, commit messages and API descriptions are written for a reader who is new and in a hurry. Say what a thing does, what it takes and what it returns. Leave out jargon you could explain in a sentence.

### 9. Real data stays out of this repository

Earth-2 is the destination for real data, not a place to keep it. No real records, no real boundary files with real names, no credentials, and no samples "just for testing" are ever committed, logged or attached to an issue. Transforms that touch real data live in their own repositories, owned by whoever holds that data.

## Where the ideas come from

Earth-2 stands on other people's work. Read these before proposing a big change:

- **[Making a world](https://udara.io/making-a-world/)** (udara.io): a write-up on building a world procedurally. We took the rule that every random choice comes from (seed, kind, entity, index), so a tree, a building or a map tile is the same however and whenever it is generated.
- **[RealSim](https://x.com/TweetEdMiller/status/2132871630397329916)** (Edward Miller, FRONTIERS): a prototype that simulates a real city through a synthetic population fitted to census data, each person with a daily routine, checked against real sensor readings. It is the model for where Earth-2's people and fits are heading: synthetic, fitted to real structure, and tested against something measurable.

If something else shaped your contribution, add it here.

## What we want help with

- **Realism:** erosion, climate zones, coastlines, varied cities, road networks, scripts and sound changes.
- **Fits:** more boundary systems than DIGIT HCM, better shapes, fewer fragments.
- **Ports:** the pick functions in more languages, checked against `testvectors.json`.
- **The globe:** rendering speed, layers, mobile, accessibility.
- **Docs:** tutorials, worked examples, and fixes for anything that confused you.

If you are not sure your idea fits, open an issue and ask. A good question is a contribution too.
