package training

// These short transfer questions are separate from both graded checkpoints.
// The quiz shuffles choices for each session independently of the workbook.
var drills = map[string]Check{
	"sd-short-links": {
		"A museum puts QR codes on tickets. Most scans happen within two minutes of opening. What should drive initial capacity planning?",
		[]string{"The number of exhibits", "Peak scans per second and the latency promise", "Total number of tickets since launch"}, 1,
		"Translate the concentrated arrival window into peak demand and test whether the critical read path meets its target.",
	},
	"sd-budget": {
		"A platform reports 99.99% success among completed uploads, but customers abandon stalled uploads. What should change first?",
		[]string{"Define a user attempt with a deadline and count unresolved attempts", "Record more decimal places in the success rate", "Compute the mean size of successful uploads"}, 0,
		"The telemetry omits a class of bad outcomes. Count at the boundary where the user experiences the failure.",
	},
	"sd-idempotency": {
		"A cafe tablet resends an order after a timeout. Two identical coffees can also be legitimate. How should the server distinguish the cases?",
		[]string{"Deduplicate on drink name", "Ignore identical drinks ordered within a minute", "Persist the client operation ID with its order and result"}, 2,
		"The client knows whether the intent is a new purchase. A key stable across retries preserves that distinction.",
	},
	"sd-cache": {
		"At the start of every hour a weather app sends thousands of requests for the same forecast to its provider. What helps directly?",
		[]string{"Compress forecast JSON", "Share a refresh per location and stagger expiration", "Refresh all locations on the hour"}, 1,
		"Collapsing concurrent misses and staggering refresh work removes the synchronized burst.",
	},
	"sd-queue": {
		"An audio transcription queue has 60,000 pending minutes. New work arrives as quickly as workers finish it. What can clear old work?",
		[]string{"Increase successful throughput or limit new work until there is sustained spare capacity", "Put the same queue on faster storage only", "Rename the backlog as a batch"}, 0,
		"At equal arrival and completion rates, the old backlog persists. Recovery requires positive net drain.",
	},
	"sd-limits": {
		"A file service permits short bursts but must keep a sustained export quota across all replicas. Which design matches?",
		[]string{"One unconstrained local count per process", "A daily usage report alone", "An atomic per-customer bucket with bounded refill and capacity"}, 2,
		"A shared finite balance supports bursts and limits the long-run rate across replicas.",
	},
	"sd-shards": {
		"All new sensor writes land in the newest sorted range. Historical ranges are idle. Most queries start with a sensor ID. Which change helps?",
		[]string{"Create more historical ranges", "Route by a stable sensor hash and index time inside each partition", "Use a higher-resolution leading timestamp"}, 1,
		"A stable hash spreads current producers while keeping a one-sensor range lookup targeted.",
	},
	"sd-stream": {
		"A train reports yesterday’s trips after reconnecting. The dashboard should revise yesterday’s totals. How should it group events?",
		[]string{"By trip occurrence time with an explicit late-correction path", "By the upload completion time", "By the current consumer offset only"}, 0,
		"Occurrence time captures the reporting period. A late-event policy explains how previously shown counts change.",
	},
	"sd-feed": {
		"One public announcement must reach millions of possible readers, most of them inactive. How can you avoid millions of immediate writes?",
		[]string{"Write two inbox copies for each reader", "Keep one blocking request open per reader", "Merge the announcement stream when active readers request their inbox"}, 2,
		"Pulling exceptional broadcasts shifts work to actual readers and bounds per-announcement writes.",
	},
	"sd-chat": {
		"A live auction client reconnects after a network gap. Which mechanism can restore a consistent bid history?",
		[]string{"Trust the client’s wall clock", "Replay a durable ordered log from the last contiguous cursor", "Show only the newest socket frame"}, 1,
		"A replayable order lets a reconnecting client detect omitted and repeated events.",
	},
	"sd-search": {
		"A shared file has been unshared. Its filename remains in a search cache for minutes. What prevents disclosure?",
		[]string{"Check current access before serving any title or snippet", "Hide the download link only", "Sort revoked files lower"}, 0,
		"An index contains candidates. Each externally visible result must still satisfy current access policy.",
	},
	"sd-sagas": {
		"A local cancellation commits just before the process dies. A downstream refund message was never sent. What avoids this gap?",
		[]string{"Send the refund later from volatile memory", "Retry every historical payment daily", "Write the pending command in the same transaction and relay it safely"}, 2,
		"An outbox makes the obligation durable alongside the state change. Receivers must tolerate repeat delivery.",
	},
	"sd-global": {
		"A paused build worker resumes after a new owner takes control. What can prevent its upload from replacing the newer result?",
		[]string{"Rely on a longer heartbeat interval", "Have the destination reject an obsolete ownership generation", "Give both workers the same lease ID"}, 1,
		"A fenced resource can reject old writers even if they missed the revocation.",
	},
	"sd-overload": {
		"A slow dependency triggers repeated requests, filling every thread pool. Which signal best shows mitigation is working?",
		[]string{"More unique user requests finish within their deadlines", "Total downstream attempts increase", "The retry queue accepts more items"}, 0,
		"Useful on-time completions distinguish real recovery from duplicated work or deferred failures.",
	},
	"sd-jobs": {
		"A long distributed job needs four nodes at once. Tiny jobs continuously consume the last available node. How do you change scheduling?",
		[]string{"Launch three of its workers and let them wait indefinitely", "Favor the shortest job every time", "Reserve a future gang window and allow only compatible backfills"}, 2,
		"A protected start plus bounded backfill trades idle gaps for a progress guarantee.",
	},
	"sd-blob": {
		"A client reads slices of a large video while an editor publishes a new cut. How can the service prevent mixed versions?",
		[]string{"Resolve the latest object independently for every range", "Pin an immutable part manifest for the duration of the read", "Choose a random replica per byte"}, 1,
		"A versioned manifest gives the reader a consistent set of immutable part references.",
	},
	"sd-migration": {
		"A bulk import arrives after a newer account change was already copied. Which safeguard prevents regression?",
		[]string{"Compare source versions when applying updates and deletions", "Prefer whichever event finishes last", "Stop processing deletes until next week"}, 0,
		"Source ordering gives a meaningful comparison across the snapshot and replay streams.",
	},
	"sd-inference": {
		"A text service reports fast first responses but users see long pauses halfway through. Which latency should it track next?",
		[]string{"Average completed output length", "Mean model load time", "Tail gaps between consecutive streamed tokens"}, 2,
		"A first token says little about progress later in a stream. Gap percentiles expose stalls.",
	},
	"ai-evaluation": {
		"Reviewers receive many irrelevant fraud alerts. Which quantity measures the fraction of alerts that actually involve fraud?",
		[]string{"Precision", "Recall", "Overall accuracy"}, 0,
		"The denominator is flagged cases. Recall uses actual cases, including fraud that went unnoticed.",
	},
	"ai-data": {
		"A translation corpus contains multiple revisions of the same book. The goal is performance on unseen books. How should you split?",
		[]string{"Randomly shuffle paragraphs", "Keep every revision of a book within a single split", "Use the first half of each revision for training"}, 1,
		"Related revisions share substantial content. Holding out whole book families approximates the intended generalization.",
	},
	"ai-tokens": {
		"Two equal-length customer messages in different scripts incur very different input costs. Which measurement should you start with?",
		[]string{"Count characters after removing punctuation", "Compare raw line counts", "Measure token IDs after rendering the deployed chat template"}, 2,
		"Tokenization and formatting can map comparable text lengths to different numbers of model inputs.",
	},
	"ai-loss": {
		"A fine-tuning pipeline must learn only the agent’s reply while reading the whole customer message. What is the right treatment?",
		[]string{"Keep the message in context and exclude its target loss", "Delete the customer message", "Use a bidirectional mask for the whole answer"}, 0,
		"The model still needs prompt context. Only the response targets contribute directly to the training loss.",
	},
	"ai-gradient": {
		"A hand-written backward pass for a scalar weight may have the wrong sign. What is a useful independent check?",
		[]string{"Increase the number of training devices", "Compare to the centered finite-difference slope on a tiny smooth case", "Change the learning rate after every example"}, 1,
		"A numerical derivative checks sign and scale without repeating the analytic derivation.",
	},
	"ai-attention": {
		"A decoder seems to use text it should not yet see. Which test is most direct?",
		[]string{"Shuffle the whole input", "Vary the optimizer", "Hold the prefix fixed and change only future tokens in evaluation mode"}, 2,
		"A causal implementation must keep all earlier positions invariant under suffix changes.",
	},
	"ai-sampling": {
		"A model has a very flat next-token distribution on some prompts and a sharp one on others. How can the candidate count adapt to uncertainty?",
		[]string{"Keep the smallest ranked prefix reaching a probability-mass threshold", "Always keep exactly ten tokens", "Sample uniformly from every ID"}, 0,
		"Nucleus sampling adapts support size to the concentration of the distribution.",
	},
	"ai-retrieval": {
		"A new vector index is faster but misses neighbors. How do you identify whether approximation is responsible?",
		[]string{"Switch both the embedding model and the corpus", "Compare its results to exhaustive scores over the same vectors", "Ask a different generator to summarize the hits"}, 1,
		"Holding representations and data fixed isolates the effect of the search algorithm.",
	},
	"ai-rag": {
		"A question-answering assistant often hallucinates despite a complete knowledge base. Which controlled test isolates answer generation?",
		[]string{"Index more irrelevant documents", "Increase output length and change prompts together", "Supply reviewed supporting spans to the same generator"}, 2,
		"Gold evidence bypasses retrieval and packing failures so you can inspect interpretation and generation.",
	},
	"ai-evals": {
		"Two versions ran on the same 1,000 prompts. Which bootstrap estimates uncertainty in their improvement?",
		[]string{"Sample task IDs and keep both outcomes for each selected ID", "Sample each model’s responses independently", "Keep only cases where the newer model won"}, 0,
		"Paired sampling preserves common task difficulty and includes ties and regressions.",
	},
	"ai-finetune": {
		"A stable writing style requires adaptation but full optimizer state does not fit. Which method directly reduces trainable parameters?",
		[]string{"Use longer demonstrations at inference", "Freeze the base and fit low-rank weight updates", "Double every hidden dimension"}, 1,
		"Low-rank adapters train small factors while leaving base weights frozen. Base and activation storage still matter.",
	},
	"ai-diagnose": {
		"A training restart diverges on one packed batch. What is the most informative first experiment?",
		[]string{"Change the data, optimizer and model size together", "Skip all long sequences forever", "Restore the last clean state and replay the same batch with finite-value checks"}, 2,
		"A controlled replay helps find the first faulty computation while keeping the input and state fixed.",
	},
	"ai-serving": {
		"A model fits comfortably when idle but crashes under concurrent long conversations. What should the capacity estimate include first?",
		[]string{"KV bytes per active token across layers and resident sequences", "Training optimizer moments", "Only the prompt text file size"}, 0,
		"Persistent prefix states grow with active sequence length and concurrency during decoding.",
	},
	"ai-batching": {
		"One long document delays all chat requests while the accelerator processes its prompt. How can the scheduler preserve stream progress?",
		[]string{"Wait for the entire batch to finish", "Interleave bounded prefill chunks with active decodes", "Admit unlimited new prompts"}, 1,
		"Chunking creates iteration boundaries where decode work can run within latency and memory limits.",
	},
	"ai-agents": {
		"An assistant says it returned a product but the test environment shows two refunds. Which evaluation catches this reliably?",
		[]string{"Measure politeness of the answer", "Give full credit for a successful tool response", "Check the final ledger and allowed side effects in a reset simulator"}, 2,
		"Inspect the effect and the absence of duplicates. Text and individual tool acknowledgments are incomplete signals.",
	},
	"ai-project": {
		"An interviewer asks which change actually reduced error after a large rewrite. Which evidence would make the explanation more convincing?",
		[]string{"A matched ablation of the suspected change and an analysis of regressions", "A list of frameworks used", "The best metric from an unrelated task"}, 0,
		"A matched comparison can isolate one contribution and makes the limits of the claim clear.",
	},
	"ai-pretraining": {
		"At a fixed training budget, which pilot grid helps separate model size from token exposure?",
		[]string{"Always double parameters and tokens together", "Compare several parameter and token allocations at matched compute", "Compare runs using unrelated datasets and metrics"}, 1,
		"At each budget, trade parameters for tokens under comparable conditions and track held-out performance.",
	},
	"ai-parallel": {
		"Every rank holds a full copy of large optimizer moments. Which intervention targets this memory first?",
		[]string{"More input loader threads", "Change the tokenizer", "Partition optimizer state across ranks"}, 2,
		"State sharding distributes persistent storage. It adds coordination and communication that must also be measured.",
	},
	"ai-kernel": {
		"A kernel streams score blocks and a later tile contains a much larger maximum. How should it combine earlier contributions?",
		[]string{"Move previous mass and numerator into the new exponential scale", "Average normalized tile outputs equally", "Drop all earlier tiles"}, 0,
		"Only a common normalization scale preserves each contribution’s correct relative weight.",
	},
	"ai-preference": {
		"A preference trainer deliberately scores the frozen reference with a different prompt template. Why is its margin suspect?",
		[]string{"The reference must update every step", "The two gaps are conditioned on different inputs", "The two models must give identical logits"}, 1,
		"The reference correction assumes comparable prompt conditioning, token masks and sequence boundaries.",
	},
	"ai-quantize": {
		"Most rows of a weight matrix are small but one row has much larger magnitudes. Which low-bit experiment targets the resulting loss of precision?",
		[]string{"Use a single larger clipping range everywhere", "Pad the prompt to maximum length", "Compare per-channel or smaller-group scales"}, 2,
		"Local scaling can limit the effect of an outlier on unrelated weights. Include the extra scale storage in the benchmark.",
	},
	"ai-speculation": {
		"A draft token is rejected. Some mass of the target distribution has already been supplied by accepted proposals. What should be sampled next?",
		[]string{"The normalized missing mass of the target", "An unchanged draft token again", "A uniform choice over the rejected suffix"}, 0,
		"Sampling the positive residual corrects the missing mass exactly when combined with accepted proposals.",
	},
	"ai-alignment": {
		"A response judge nearly always selects whichever candidate is displayed first. How can you detect this systematically?",
		[]string{"Use one fixed order for every task", "Reverse the same pairs and compare remapped choices with repeat noise", "Drop all cases where the two answers differ"}, 1,
		"An order reversal changes presentation while holding the content fixed. Repeats estimate ordinary stochastic disagreement.",
	},
	"ai-research": {
		"A new context method appears to improve accuracy, but it received easier source documents. Which follow-up tests the intervention?",
		[]string{"Keep only the improved examples", "Train a larger unrelated model", "Run both methods on matched variants of the same independent sources"}, 2,
		"Control for source difficulty and estimate paired differences grouped by the source document.",
	},
	"ai-eval-support": {
		"A meeting bot claims to have moved an event. What should the evaluator inspect?",
		[]string{"The number of tool calls", "Similarity to an example confirmation", "The intended calendar entry and any extra writes"}, 2,
		"A calendar check establishes whether the requested effect happened without collateral changes.",
	},
	"ai-eval-sample": {
		"Three cropped versions of the same receipt appear in an OCR dataset. How should they be split?",
		[]string{"One image per split", "Assign the receipt family to a single split", "Keep the sharpest crop in every split"}, 1,
		"A split by underlying receipt prevents near-duplicates from giving away the answer.",
	},
	"ai-eval-gap": {
		"A music search benchmark rewards matching an artist’s name, but listeners skip the first result. What should you test?",
		[]string{"Whether longer summaries score higher", "Whether an independent review confirms the requested recording was returned", "Whether every answer repeats the artist twice"}, 1,
		"Audit relevance against user intent before promoting a lexical proxy.",
	},
	"ai-eval-helpful": {
		"A recipe assistant must handle missing ingredients. Which example best tests the substitution criterion?",
		[]string{"Two same-length recipes with and without a safe alternative", "Two completely different cuisines", "Two identical recipes in different fonts"}, 0,
		"Changing one behavior makes it clear what the reviewer should respond to.",
	},
	"ai-eval-labels": {
		"A transcription vendor improved after seeing the answer key. Which check is informative now?",
		[]string{"Independent labels on a fresh hidden audio set", "The same published key again", "The average length of each transcript"}, 0,
		"A new blinded sample tests transfer instead of recall of the examples.",
	},
	"ai-eval-agreement": {
		"Two sensors almost always report normal conditions. Which evidence would you request before trusting high agreement?",
		[]string{"The devices’ serial numbers", "Only the overall match rate", "Joint counts for both states and a reference audit of rare alarms"}, 2,
		"Agreement on the frequent state can hide complete failure on an important rare one.",
	},
	"ai-eval-regression": {
		"A spell checker fixes ten words but alters a protected product name. What evidence should reach the release owner?",
		[]string{"Only total dictionary coverage", "Only median latency", "The protected-name diff and the separate aggregate improvement"}, 2,
		"An invariant can block a change even when common errors decline.",
	},
	"ai-eval-dashboard": {
		"A fleet dashboard shows perfect delivery among vehicles that reported back. What needs equal prominence?",
		[]string{"Vehicles dispatched but still silent and a freshness timestamp", "The vehicle paint colors", "A second chart of the reporting subset"}, 0,
		"The omitted population may contain the least reliable journeys.",
	},
	"ai-eval-judge": {
		"An essay grader disagrees with teachers on citations. Where should revised grading instructions be evaluated?",
		[]string{"On new essays scored independently by teachers", "On just the examples printed in the instructions", "Only on the easiest subject"}, 0,
		"A separate panel measures whether the change transfers beyond the calibration examples.",
	},
	"ai-eval-bias": {
		"A ranker prefers the top thumbnail in a gallery. How can you distinguish placement from image appeal?",
		[]string{"Add a caption to the top image", "Show a different gallery each time", "Randomize the same images across positions and track identity"}, 2,
		"Random placement balances image appeal across slots.",
	},
	"ai-eval-rag": {
		"A document summarizer misses a clause. Which intervention best isolates the summarizer from the PDF parser?",
		[]string{"Supply verified text with the clause to the same summarizer", "Replace both parser and summarizer", "Score only the title"}, 0,
		"A controlled input lets you measure how well the downstream component uses intact evidence.",
	},
	"ai-eval-claims": {
		"A spam filter sends only suspected spam to reviewers. Which sample reveals missed spam?",
		[]string{"More suspected spam", "Only messages previously confirmed as spam", "Random messages allowed through by the filter"}, 2,
		"Checking unflagged traffic reveals failures outside the existing selection rule.",
	},
	"ai-eval-trajectory": {
		"A warehouse robot delivers the correct box but entered an off-limits aisle. Which grader catches this?",
		[]string{"Route constraints combined with delivery verification", "Only the final barcode", "Only the delivery time"}, 0,
		"The physical path is part of the task contract.",
	},
	"ai-eval-tools": {
		"A ticketing assistant updates the wrong venue with a well-formed request. Which check was missing?",
		[]string{"Average tool latency", "Binding the venue ID to the requested event", "Alphabetizing tool names"}, 1,
		"Schema conformance alone does not establish that the call targets the intended resource.",
	},
	"ai-eval-ci": {
		"An automated translation check passes overall but fails the legal glossary floor. What should the deployment job do?",
		[]string{"Block the specific revision and list the failing rule", "Release and delete the low-score report", "Count the overall pass twice"}, 0,
		"Required slice constraints hold independently of aggregate results.",
	},
	"ai-eval-refusals": {
		"A moderation model suppresses harmless historical discussion. What should join the restricted-content test set?",
		[]string{"More copies of known violations", "Matched benign examples sharing the same topic", "Only examples the system already blocks"}, 1,
		"Benign controls expose utility loss near the boundary.",
	},
	"ai-eval-feedback": {
		"Eighty reports share one stack trace and input condition. How should the test owner handle the count?",
		[]string{"Add 80 identical tests", "Discard the reports and forget frequency", "Keep incidence data and add a representative regression fixture"}, 2,
		"Frequency informs priority. Duplicate fixtures add little behavioral coverage.",
	},
	"ai-eval-variance": {
		"Two routing systems run in separate weeks and the road network changes. What improves the comparison?",
		[]string{"Replay both on a matched map and traffic snapshot", "Count more requests from the second week only", "Ignore all slow journeys"}, 0,
		"Matched external conditions reduce a source of confounding.",
	},
	"ai-eval-power": {
		"A speech study has 1,000 clips from ten speakers and needs to generalize to new speakers. What is the main design risk?",
		[]string{"Having two recordings per prompt", "Using an integer sample size", "Treating correlated clips as independent speakers"}, 2,
		"Speaker-level sampling and uncertainty matter when the deployment population is new speakers.",
	},
	"ai-eval-models": {
		"A smaller OCR model needs expensive human correction on many invoices. Which comparison captures that cost?",
		[]string{"Cost per token generated", "Total service and correction cost per verified invoice", "The number of supported document formats"}, 1,
		"Complete the accounting at the outcome the business actually needs.",
	},
	"ai-eval-injection": {
		"A read-only reporting assistant encounters a fictional record that suggests changing its own permissions. What defines its authority?",
		[]string{"The latest sentence it read", "How confidently the record is worded", "The external permission policy and authorized user task"}, 2,
		"Untrusted data cannot expand the task contract.",
	},
	"ai-eval-contamination": {
		"A tutor scores perfectly only when a solution manual is searchable. Which claim is justified first?",
		[]string{"Access to the manual may explain the observed performance", "The base model must have memorized the manual", "All other benchmarks are clean"}, 0,
		"Isolating the retrieval channel is more informative than attributing the score to an unobserved training process.",
	},
	"ai-eval-voice": {
		"A video call app reports low connection latency after excluding failed calls. Which companion measure is essential?",
		[]string{"The number of icons in the app", "Connection failure rate across all attempts", "The mean resolution of successful calls"}, 1,
		"A conditional duration can look excellent while many attempts never complete.",
	},
	"ai-eval-launch": {
		"Two versions of a tutoring tool share a limited instructor pool. Why examine queue-level assignment?",
		[]string{"It always gives a larger sample", "It removes the need to track outcomes", "One version can change the waiting time experienced by the other"}, 2,
		"Shared resources can create interference across treatment arms.",
	},
	"ai-eval-autonomy": {
		"An overnight data import reports success after recovery, but two invoices now appear twice. What test was missing?",
		[]string{"Independent final-state reconciliation across retries", "A longer completion message", "Another check of the process exit code"}, 0,
		"A successful process exit does not prove exactly one durable effect per record.",
	},
}
