# Eval engineering practice

Open **Interview training → AI & LLMs → Practice evals** with a profile selected. Start with **Build a support agent eval from scratch**. The path covers 25 interview problems in three levels. Each case asks you to defend a decision, calculate a result and handle a follow-up that changes the problem.

The topics come from [Suraj Sharma’s interview practice list](https://x.com/suraj_sharma14/status/2138855238195171716). The scenarios, synthetic fixtures, graders and worked answers are original. No production logs or model credentials are needed.

## First session

1. Open **Try it · Build a test suite** in Learn. A library agent passes one renewal test. Add a case where another reader has a hold. Check that the expected action follows policy, then compare it with the agent’s action. Change just one input at a time until you have covered all four combinations.
2. Select **Start case**. The scored exercise concerns order cancellations. Write down who can authorize a change and what evidence you need. After **Reveal constraints**, define two contrasting orders, their expected replies and the only acceptable changes to the store.
3. Calculate the overall score. Implement the grader in Python or JavaScript and choose **Run tests**. Try a custom input where the agent’s reply sounds right but the stored state is wrong. Explain whether one forbidden change should block launch.
4. Answer the follow-up, assess your work and rate the attempt. **Read worked answer** lets you compare your reasoning after saving. A retry changes the numbers or question, the checkpoint and the follow-up.

![An example suite catches an agent renewing a verified member’s book despite a hold](images/eval-suite.png)

## Practice map

Every case includes a guided example, hints, a quantitative check and an interview. **Lab** adds a coding task. **Repair** is a lab with a deliberately faulty starter. **Simulation** lets you change inputs before the interview without affecting the score.

### Beginner · Build a measurement

| Case | What to produce | Practice |
| --- | --- | --- |
| 01 · Support orders | A fixture and a grader for the action, reply and final state | Lab · Simulation |
| 02 · Sampling | A sampler for 500 synthetic log rows that rejects restricted records and returns 50 distinct cases | Lab · Simulation |
| 03 · Misleading scores | An explanation for high offline scores and unhappy users, with a plan to test it | Interview |
| 04 · Helpfulness | A pass rule with examples on either side of the boundary | Simulation |
| 05 · Label quality | A calibration, adjudication and drift-monitoring process | Interview |
| 06 · Agreement | A chance-adjusted agreement measure and a response to disagreements | Lab |
| 07 · Prompt regressions | A paired comparison that preserves losses on critical cases | Repair |
| 08 · Reporting | A dashboard that shows denominators, uncertainty and release blockers | Interview |

### Intermediate · Check the grader and the agent

| Case | What to produce | Practice |
| --- | --- | --- |
| 09 · Judge calibration | A rule for accepting, rejecting or escalating a judgment to a person | Lab · Simulation |
| 10 · Judge bias | An order-swap test and a separate control for verbosity | Lab |
| 11 · Retrieval | A breakdown of retrieval, context selection, grounding and answer failures | Lab |
| 12 · Unsupported claims | A claim audit with evidence checks and a plan for unverifiable claims | Interview |
| 13 · Agent behavior | A trace grader that accepts equivalent paths and checks the end state | Lab |
| 14 · Tool use | Checks for tool choice, arguments, authorization and ordering | Repair |
| 15 · Continuous integration | A gate that catches incomplete evidence, critical failures and weak high-risk groups | Repair |
| 16 · Refusals | Separate measures for over-refusal, unsafe answers and requests needing clarification | Lab |
| 17 · Production feedback | An intake rule that admits reproducible cases and quarantines conflicting labels | Lab |

### Advanced · Decide whether to launch

| Case | What to produce | Practice |
| --- | --- | --- |
| 18 · Run variance | An investigation separating sampling, model and grader variation | Interview |
| 19 · Sample size | A paired study with a minimum meaningful gain and an independent sampling unit | Simulation |
| 20 · Model selection | A cost-per-success comparison subject to latency and quality floors | Lab |
| 21 · Prompt injection | A defensive suite with benign controls, fictional data and isolated tools | Interview |
| 22 · Contamination | A benchmark audit with fresh controls and a cautious interpretation of the gap | Interview |
| 23 · Voice | A measure of audible stop delay, lost interruptions and false stops | Repair · Simulation |
| 24 · Launch experiment | An offline replay and a decision about when a live comparison is justified | Interview |
| 25 · Long-running agent | An audit of two hours of work, including retries, budgets, effects and final artifacts | Lab |

## Rehearse the defense

Choose **Pattern quiz** to recognize the same issue in unfamiliar scenarios. **Mock interview → Three rounds** draws from your current filters and favors a lab, a discussion and an advanced challenge. Saved drafts stay out of the draw. Before looking at feedback, name one way your metric could improve while the user experience gets worse.

Use **Skills to revisit** after rating a missed criterion, or **Due now** to rehearse past cases. **Review my answer** is optional when AI coaching is configured. It uses the submitted answer and relevant lab work. Keep customer data and credentials out of the response. See the [training guide](guide.md#system-design-and-ai-engineering) for rating rules, privacy and drafts.
