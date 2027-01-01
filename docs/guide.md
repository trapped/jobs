# Using Jobs

[Setup](../README.md#run-locally) · [Keyword syntax](#keywords) · [Add a board](catalog.md#start-with-one-employer) · [CV and LinkedIn](#build-a-cv-and-linkedin-profile) · [Interview training](#interview-training)

## Find a job

1. Under **Discover**, type one or more roles separated by commas. Leave the location blank to search everywhere. Use **Filters** to set pay, workplace, employment type, required skills and preferences.
2. A new search looks at the shared catalog. If it is empty, [choose a board](catalog.md) or use **Add job** to enter a listing yourself. Jobs keeps manually added entries under **Added by you**.
3. **Matches** have evidence for your requirements. **Needs checking** highlights missing details. Open a listing to review the original terms. A quoted salary can use a different currency or time period from your minimum.
4. Save the search for repeat visits. You can refresh it manually or schedule daily or weekly runs. Each run captures a snapshot. Later changes to the shared catalog appear on a subsequent run.
5. Check **Board catalog** for source health. A provider can publish a summary first and a full description later. A failed check can leave an older listing visible. Confirm availability on the employer’s site before applying.

Searching by title works without AI. To compare ambiguous titles, disable exact matching, use a plain role and turn on assistance under **Filters**. This option requires an [AI connection](configuration.md#environment-variables). A scheduled search can repeat this request.

### Keywords

Use **Exact keywords** to build an expression or enter one directly into **Role or keywords**. Quotes and operators activate exact matching. **Filter results** narrows the current view.

| Expression | What it finds |
| --- | --- |
| `"product designer"` | Adjacent words, ignoring case and accents. |
| `title:((data OR business) AND analyst*)` | A title containing either alternative and a word starting with “analyst”. |
| `=sql -intern` | The whole word “sql”, excluding “intern”. |
| `company:"Example Studio" location:Spain` | Both terms in their respective fields. |
| `title:designer NOT description:internship` | A title match with an exclusion in the available description. |
| `place:Switzerland title:staff` | A title match and a Swiss location, including recognized city and country aliases. Use `location:` for literal text. |

### Portfolios

A portfolio groups employers. Membership alone does not establish that an employer is hiring. Under **Portfolios**, browse all groups or choose one through the menu. **Hiring now** shows companies with confirmed listings. A company can belong to several groups and a shared board can list several brands.

Use **Browse portfolio jobs** to explore the current catalog or **Use in search** to apply a group to your next search. Saved portfolio searches include new members as the catalog changes. For an imported Swiss group, **Browse Swiss jobs** adds a location filter. The group’s unfiltered totals include jobs in other countries.

### EURES

Select **EURES** in Discover and open **EURES coverage**. The central portal, European Job Days and EURES Slovakia have separate boards. Use **Tracked on the central portal** to add a job title or employer. These terms apply across profiles and can go to EURES when checks are enabled. Keep private details out of them.

Copying a browser link may include a profile, opening or saved search identifier. To share a vacancy, use **View listing** and copy the employer’s public address after checking it for private query parameters.

### Board status

Existing watchlists show the last check, completeness and listing counts. **New this run** limits results to listings first seen since the current run started. **Posted** is the employer’s publication date where available. **Last seen** records the latest confirmation.

With automatic checks enabled, **Prioritize first check** advances a pending board when its provider permits it. **Retry this board** requests an earlier retry after a failed check. It respects provider pauses and keeps the saved page position.

## Prepare and track

1. In **Profiles**, add a person, comma-separated skills and one verified career fact per line. Contact details and a PDF résumé are optional. Switch between people to compare one listing. Searches and the catalog are shared, while applications, files and notes belong to the selected person.
2. Use **Shortlist** to save an opening. Choose **Manage** to edit it or **Track** to record an application made elsewhere. **Start preparing** unlocks review. Add questions yourself or read supported public Greenhouse questions.
3. You can draft a letter yourself, or explicitly select career facts and request a draft through Bifrost. Check the text against the facts before use. With Browserless configured, export a PDF using a disposable Chromium session.
4. Mark materials reviewed. A changed listing or profile needs another review. **View listing** opens the employer's website. Complete and submit the application yourself. Jobs has no submission endpoint or submission automation.
5. Record the stage, next action, date and notes. **Pipeline** puts dated follow-ups first. Select **Show due** to see active applications due today or earlier, using the UTC calendar day. The timeline records stage updates. Archiving hides a profile or search while preserving the database history.

## Build a CV and LinkedIn profile

1. Select the person in **Profiles**, then open **CV & LinkedIn**. The first draft starts with their contact details, headline and skills. Edit the CV directly, insert individual career facts or choose **Import PDF or text**. You can read a saved PDF, choose a local PDF or paste a CV or LinkedIn export.
2. Check the source text, especially columns, dates and names. The local reader accepts up to 6 MiB, 30 pages and 24,000 characters of selectable text. For an image scan or locked document, paste the text or use an unlocked text export. **Extract locally** recognizes common section headings. **Extract with AI** sends all the text you see to Bifrost. Remove sensitive details first. Compare the proposed changes and select which sections to apply.
3. Give this edition a title. Set a target role or use a saved job to bring in its description. Review the text before using it. In **LinkedIn**, draft the headline, About, experience, education, skills, featured work and credentials. Choose **Use CV sections** or **Use LinkedIn sections** to bring content across in either direction. Copy sections into LinkedIn yourself. Jobs never signs into LinkedIn.
4. **Review** runs local checks. With Bifrost configured, **Draft with AI** uses the document sections and saved fact lines you select. AI review reads the selected document. Both include the target, if present. **Revise from feedback** lets you edit the suggested changes as writing guidance before requesting a new draft. Check all claims against your records. A warning about unmatched numbers is only a prompt to inspect them. **Update verified profile** is a separate, confirmed change that can invalidate application reviews.
5. **Save edition** keeps both documents and the target together. **History** lets you load a previous edition and save it as a new version. If another tab saves first, compare your changes with the newer edition. Sections edited in both tabs start unchecked.
6. **Print / Save as PDF** prints the CV alone. With Browserless configured, **Save PDF to profile** saves the edition and adds the rendered PDF to Documents for use in applications. Otherwise upload your printed PDF in Profiles.

Reading a local file does not upload it. Choosing a saved PDF downloads a copy from Jobs. Local extraction runs on the device. Saved editions and documents are available to trusted workspace users. The AI gateway receives the text you choose to send, including any personal details embedded in that text.

## Interview training

Open **Interview training** with a profile selected. Choose **LeetCode**, **System design** or **AI & LLMs**. Each track shows its own progress and due reviews. You can start at any level. **Up next** prioritizes due reviews, then saved drafts and new topics within your filters.

### LeetCode

The coding course includes 30 original lessons across three levels. Start with loops and arrays, build up to traversal and greedy algorithms, then tackle weighted graphs, advanced searches and dynamic programming.

1. In **Learn**, predict the next row of the worked example before revealing it. Replay the trace and answer the checkpoint. The beginner lessons include a language primer. In **Problem**, implement `solve` in Python or JavaScript. Use the timer for interview practice.
2. **Run tests** checks examples and edge cases locally. Use **Custom input** to pass a JSON array with one element per argument. For a function taking one list, try `[[4,-7,2]]`. The Python interpreter supports a subset of Python. Both runtimes have time and memory limits. Submitted code never runs on the Jobs server.
3. Reveal hints one at a time, read the worked solution and complexity analysis, or ask for an AI hint or review. Coaching sends the exercise, language, code, question and test summary through Bifrost. Reflection notes stay out of this request. Save a draft to resume on another device. **History** shows recent attempts. Each optional LeetCode link opens a related problem on the external site.
4. Rate an attempt to schedule recall. **Again** brings it back in ten minutes. **Hard** requires passing the tests and schedules a day. **Good** and **Easy** start at two and four days and grow to 90 days. They require a first-try checkpoint and a pass without hints, early AI review or a revealed solution. Early clean practice keeps the scheduled date. Three consecutive scheduled clean solves count as retained.

**Pattern quiz** draws up to five scenarios from the lessons matching your current filters. Choose a strategy before you see the topic. Each answer explains the trade-offs. Retry just the questions you missed or open the associated lessons. Quiz results stay in the current dialog and never move a review date.

**LeetCode log** keeps your result for the related problem separate from the lesson. Mark it in progress, flag it to try again, or record a solve. Paste your own solution and summarize the problem in your own words for optional AI help. This sends the problem name, your summary, code, language and question. It excludes both sets of notes. The log accepts Python, JavaScript, TypeScript, Java, C++, Go, Rust and C# for feedback. Jobs never runs the pasted code. Use **LeetCode to retry** and **LeetCode solved** to find those problems again.

**Needs work** finds practiced lessons without a current clean streak. Each return starts with a fresh editor, an alternating checkpoint and a different test input unless you saved a draft. Scores are self-reported study aids. Jobs does not import submissions from a LeetCode account.

### System design and AI engineering

**System design** has 18 cases. Start with a short link service, a latency budget and safe retries. Practice partitioning, feeds, chat, streaming and multi-service checkout. Advanced cases cover failover, overload, GPU scheduling, artifact storage, live migrations and a streaming inference service.

**AI & LLMs** has 49 cases. Select **Role focus** to combine shared foundations with applied AI, research engineering or ML infrastructure. Practice gradients, causal attention, decoding, retrieval, model evaluation and the decisions behind a real project. Later interviews cover post-training, GPU kernels, distributed training, inference, safety gates and experimental design. These original practice cases do not represent any particular employer’s interview questions.

Select **Practice evals** under **AI & LLMs** for a [25-case eval engineering path](evals.md). Start with a support agent, sample and label cases, evaluate a judge, then decide when to block a release. The path has its own progress counts, review list, quiz and mock draw. A rating counts toward both the path and the AI track. **Back to all AI** clears the path filters.

1. **Learn** introduces one idea, a worked example, a common mistake and a reading. For a timed run, choose **Mock interview** on the plan or **Start timed mock** in the lesson. The plan draws from matching cases without drafts. The timer is a practice aid. Time expiring never submits an answer.
2. **Scope** asks for clarifying questions before you see the constraints. In **Build**, show the reasoning behind an estimate, explain your trade-offs and plan the tests. Add optional flow steps to sketch a sequence diagram. **With code labs** finds the 34 cases across both tracks with local Python or JavaScript work. Ten **Debugging labs** start with a runnable implementation that passes some examples and fails others. Reproduce the issue, explain why it happens, then check your repair.
3. **Adapt** introduces a new constraint. Ask the optional **AI interviewer** for another question about your own answer. Guided practice also offers hints. **Review** compares your answer with a case-specific rubric. Mock mode hides help and defers the estimate check until review. Save a draft to preserve the step, timer, responses, diagram, lab work and notes.
4. **Review my answer** asks Bifrost to critique the discussion and any lab work. The request uses the case, your responses and diagram, optional question, lab code and pass count. Your profile, notes, custom test inputs, history and reference answers stay out of this request. Leave confidential details out of your answers. You can add the suggested next step to your notes.
5. Assess each of the four criteria yourself. **Again** allows a retry after an attempt or a note. **Hard** requires all four responses, a correct checked estimate, any lab checks and a completed self-assessment. **Good** and **Easy** also require full coverage, first-try estimate and checkpoint answers and independent work. Hints, early AI critiques and opening a previous or reference answer count as help. Use **Read worked answer** after rating to compare without affecting the attempt. The next attempt changes the estimate and follow-up.

Choose **Show → Simulations** and open **Try it** in Learn to explore twelve interactive examples across both tracks. Change worker capacity, shard a hot key or partition a five-voter group. For AI, compare causal and unmasked attention, budget the KV cache or debug a running softmax. In eval engineering, try changing a label, a sampling quota, a rubric, a judge threshold, a target effect size or a playback buffer. These examples use simplified models and separate inputs. Changing them has no effect on a rating.

**Skills to revisit** filters the plan by the framing, approach, validation or follow-up criteria you marked as missed. It uses the most recent rated attempt for each case. Saving a later draft preserves that assessment.

For a longer session, choose **Mock interview → Three rounds**. The draw favors a lab, a discussion and an advanced challenge when the filters allow it. Each round starts its own timer. Rate it, read the worked answer and start the next when ready. The order can survive a reload in the same tab. **End set** clears that order. Individual attempts and saved drafts stay with the selected profile.
