# 0001: Purpose and scope

Status: proposed, 2026-12-18

## Context

The BSI publishes the Grundschutz++ catalogue as OSCAL JSON in the repository
[`BSI-Bund/Stand-der-Technik-Bibliothek`](https://github.com/BSI-Bund/Stand-der-Technik-Bibliothek), together
with CSV files and documentation of its fields. Between 2026-07-27 and 2026-12-18, 14 commits changed the
catalogue file. Some of them changed not only content but the form of the data.

Two public projects read this format today, each on its own:
[`grundschutz-docs/docs`](https://github.com/grundschutz-docs/docs) (a website generator) and
[`grundschutz-docs/rag`](https://github.com/grundschutz-docs/rag) (a dataset for retrieval). Every reader has to
answer the same questions again, and each answer can be wrong in its own way:

- **What identifies a requirement?** The readable identifier is not stable. In the change log of the website,
  comparing states by identifier instead of UUID reported 12 new and 11 removed requirements for one state where
  there was 1 new and none removed
  ([finding](https://grundschutz-docs.de/befunde/aenderungsprotokoll-ueber-id-statt-uuid/)).
- **What did the BSI change, and was it content or form?** On 2026-12-18
  ([`6f7bfa3`](https://github.com/BSI-Bund/Stand-der-Technik-Bibliothek/commit/6f7bfa3b7ff1a1be406611f80140b5821605c6f9))
  the `id` of requirements became `_<uuid>`, the readable identifier moved to the `label` property, and other
  properties changed shape. A reader that does not notice such a change keeps running and produces plausible,
  wrong output.
- **Is a number right?** A count produced and checked by the same code confirms itself, also when both are wrong.

## Decision

`catalog` turns the BSI catalogue into a checked, versioned data foundation that other tools consume without
knowing the BSI format.

**In scope:**

1. Tracking BSI states (commit, date) and watching the form of the data. A change of form stops the pipeline until a
   person has accepted it.
2. One translation of the BSI format into a canonical form, defined by a written specification with test vectors.
3. A fact book per BSI state, produced twice by independent readers. Both results must be identical.
4. All past BSI states as a regression suite.
5. Views for concrete use cases, but only for a consumer that actually uses them.
6. Releases with a manifest, checksums and provenance back to the BSI commit.

**Out of scope:**

- Pages, texts and design of a website. That stays in `docs`.
- Assessments, recommendations or interpretations of requirements. The data states what the catalogue says, and
  where the BSI's own data contradicts itself, it reports that as a fact.
- Embeddings, indexes or models. That stays with the consumers, such as `rag`.
- Anything that only a single consumer needs internally.

**Measure:** small, but exact. Every view has a consumer, every number a second, independent way to the same
result.

## Alternatives

- **Each consumer keeps reading the BSI format itself.** This is the current state. Every consumer repeats the same
  work and the same mistakes, and none of them notices a change of form on its own.
- **A shared library instead of shared data.** Consumers in different languages would need a binding each, and the
  library would only move the reading into every consumer's build. A data release can be checked once, by
  checksum, and read with any JSON parser.
- **Keep the translation inside `docs` and publish its output.** The output exists there already. But the website
  generator would then be the only reader, and its checks would be checks of its own result. A separate repository
  gives the translation its own specification, its own tests and its own releases, and it can be checked against
  a second reader that shares no code with it.
- **Generate more than is needed now** (every possible view, every format). Each view is a promise that has to be
  kept. A view without a consumer is not tested by real use.

## Evidence and limits

- Read: the BSI repository and its documentation of OSCAL fields (`documentation/datamodel/`), the git history of
  the catalogue file (14 commits, full clone), the website finding linked above.
- Assumed, not measured: that further tools besides `docs` and `rag` will want the data. The scope rule (no view
  without a consumer) keeps this assumption cheap.
- The specification, the fact book and the readers are decided in separate ADRs. This ADR only decides that they
  belong here.

## Consequences

- `docs` and `rag` can move from reading the BSI format to reading a release, one step at a time. Until then,
  `catalog` checks their results instead of replacing them.
- A change of form by the BSI delays a release until a person has looked at it. That is slower than reading on
  regardless, and it is meant to be.
- Data derived from the catalogue stays under CC BY-SA 4.0, as the BSI's licence requires; the code is
  Apache-2.0 (see `REUSE.toml`).
- New requests are measured against the out-of-scope list first.

---

Author: giordano137
