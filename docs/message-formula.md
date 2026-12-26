# The Relevant-Message Formula

A repeatable process for turning a pile of raw messages into one message that lands
with its audience. Three stages: **Scan → Collect → Craft**.

> **Formula**
>
> ```
> Message = Craft( Audience, Context )
> Context = Collect( Threads )
> Threads = Scan( Messages )
> ```
>
> In plain words: you cannot write something relevant until you have *context*, and you
> cannot have context until you have *scanned and grouped* what was actually said.

---

## Stage 1 — SCAN the messages

**Goal:** gather the raw material. Do not interpret yet — just collect, completely and faithfully.

**Inputs:** inboxes, DMs, comment threads, channels, tickets, call notes.

**Decisions to make first**
- **Scope:** which sources, which people/accounts?
- **Window:** how far back (e.g. last 30 days, or "since we last spoke")?
- **Filters:** unread only? from a specific person? containing a keyword?

**Do**
1. Pull every message in scope — sender, timestamp, channel, body, and any reply/parent reference.
2. Keep metadata: who, when, where, in-reply-to. This is what lets you rebuild threads later.
3. Capture, don't judge. Resist editing or summarizing at this stage.

**Output:** a flat, complete list of raw messages with metadata.

**Quality gate:** *Did I capture everything in scope, with enough metadata to reconstruct who-said-what-to-whom and when?*

---

## Stage 2 — COLLECT the threads & conversations

**Goal:** turn flat messages into structured context — and extract the *signals* that will drive the message.

**Do**
1. **Group into threads.** Chain messages by reply reference, subject, or participants + time proximity.
2. **Order each thread** chronologically; collapse duplicates and quoted text.
3. **Summarize each conversation** in 1–3 lines: what it's about, where it stands, what's unresolved.
4. **Extract signals** — the reusable facts that make a message relevant:

   | Signal | What to look for |
   |---|---|
   | **Topic / intent** | What does this person actually care about? |
   | **Pain / need** | Frustrations, blockers, "I wish…", repeated questions |
   | **Open loops** | Unanswered questions, promised follow-ups, "let me get back to you" |
   | **Commitments** | What either side said they'd do (and by when) |
   | **Tone & style** | Formal/casual, emoji, short/long, language |
   | **Concrete details** | Names, dates, numbers, products, places — proof you read it |
   | **Stage** | New lead, in conversation, gone quiet, ready to act |

**Output:** per audience member — a short conversation summary plus a signal sheet.

**Quality gate:** *Can I name this person's main concern and at least one concrete detail I could reference back to them?*

---

## Stage 3 — CRAFT the audience-relevant message

**Goal:** write one message whose every line is justified by a signal from Stage 2.

**The relevance bridge:** connect *their* signal to *your* point.
`Because you mentioned [their signal], here is [your relevant value].`

**Structure**
1. **Hook** — open on *their* world, not yours. Reference a concrete detail (proof you actually read).
2. **Bridge** — link that detail to the reason you're writing.
3. **Value** — the one useful thing: an answer to an open loop, an insight, an offer.
4. **Call to action** — one clear, low-friction next step.
5. **Tone-match** — mirror their length, formality, and language from the signal sheet.

**Rules**
- **One audience, one message.** If two recipients need different angles, write two.
- **One ask.** Multiple CTAs dilute the response.
- **Specific beats generic.** A referenced detail outperforms any clever line.
- **Close open loops first.** Answering an unanswered question earns the right to ask for anything.

**Output:** a finished, personalized message (or a small set, one per audience segment).

**Quality gate — the relevance test:** *Could this exact message have been sent to anyone else?*
If yes, it isn't relevant yet — go back to the signal sheet.

---

## Quick checklist

- [ ] **Scan** — scope, window, and filters set; all in-scope messages pulled with metadata.
- [ ] **Collect** — messages grouped into threads, summarized, signals extracted per person.
- [ ] **Craft** — message built on the relevance bridge; one audience, one ask, tone matched.
- [ ] **Relevance test** — it could *only* have been sent to this person.

---

## Worked example (one line per stage)

- **Scan:** pulled 42 messages from the last 30 days across email + DMs for 6 contacts.
- **Collect:** 6 threads. *Dana* — evaluating a dashboard; asked about cost tracking on **June 14**; never got an answer (open loop). Tone: brief, no fluff.
- **Craft:** *"Hi Dana — back on your June 14 question about tracking spend across providers: here's how the per-provider daily view handles it [link]. Worth a 10-min look this week?"* — references her detail, closes the open loop, one ask, matches her brief tone.

---

*Mapping to tools (optional):* Stage 1 ≈ searching/reading an inbox (e.g. Gmail thread search);
Stage 2 ≈ grouping threads + extracting signals (can be LLM-assisted); Stage 3 ≈ drafting per
recipient. The formula is tool-agnostic — it works by hand or automated.
