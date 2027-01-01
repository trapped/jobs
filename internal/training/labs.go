package training

import (
	"encoding/json"
	"math/rand/v2"
)

// Keep the full replay deterministic. The compact examples teach the API,
// then this batch checks the learner's sampler at the size of the case.
func sampleReplay() Case {
	rows := make([][3]int, 0, 500)
	for group, size := range []int{240, 120, 40} {
		for range size {
			rows = append(rows, [3]int{len(rows) + 1, group, 1})
		}
	}
	for i := range 60 {
		rows = append(rows, rows[i*6]) // retries
	}
	for i := range 40 {
		rows = append(rows, [3]int{401 + i, i % 3, 0}) // withheld
	}
	rand.New(rand.NewPCG(2, 500)).Shuffle(len(rows), func(i, j int) { rows[i], rows[j] = rows[j], rows[i] })
	args, err := json.Marshal([]any{rows, [3]int{30, 15, 5}})
	if err != nil {
		panic(err)
	}
	return Case{
		Arguments: string(args),
		Expected:  "[235,397,89,75,295,390,32,241,129,330,74,12,231,22,40,86,248,85,1,225,9,156,55,333,53,31,191,77,221,357,271,257,115,109,134,326,153,293,355,382,331,68,393,146,157,141,396,265,278,314]",
		Focus:     "Choose 50 distinct cases from 500 logs with retries and restricted rows",
	}
}

var labs = map[string]implementation{
	"sd-budget": {
		task: "Return the nearest-rank pth percentile of integer durations in ms. For nonempty input, rank = ceil(p × n / 100), counted from 1 after sorting. The percentile p is an integer from 1 through 100. Return −1 for an empty sample.", parameters: "durations, p",
		tests: []Case{
			{"[[120,10,35,14,20],80]", "35", "A slow outlier"},
			{"[[],99]", "-1", "No timings"},
			{"[[1000],1]", "1000", "One sample"},
			{"[[30,10,15,12],50]", "12", "Even count, exact rank"},
			{"[[4,4,9,10,10],41]", "9", "Round rank upward"},
			{"[[100,20,3],100]", "100", "Maximum"},
			{"[[0,12,100],1]", "0", "Smallest nonempty percentile"},
		},
		python: `def solve(durations, p):
    if not durations:
        return -1
    rank = (p * len(durations) + 99) // 100
    return sorted(durations)[rank - 1]`,
		javascript: `function solve(durations, p) {
  if (!durations.length) return -1;
  const rank = Math.ceil(p * durations.length / 100);
  return [...durations].sort((a, b) => a - b)[rank - 1];
}`,

		cost: "O(n log n) time and O(n) space for a sorted copy. A streaming service can merge histograms at the price of bucket resolution.",
	},
	"sd-limits": {
		task: "Start a single bucket full at second 0. For each [second, cost] in nondecreasing time order, add refill credits per elapsed second up to capacity. Accept and pay only if the balance covers the entire cost. Return 1 for each admission and 0 for each refusal as a list. All inputs are nonnegative integers and costs are positive.", parameters: "capacity, refill, requests",
		tests: []Case{
			{"[4,2,[[0,3],[0,3],[2,4]]]", "[1,0,1]", "Burst and refill"},
			{"[2,1,[]]", "[]", "Idle tenant"},
			{"[3,1,[[0,2],[1,3],[2,3]]]", "[1,0,1]", "A refusal spends nothing"},
			{"[2,3,[[0,2],[50,3],[50,2]]]", "[1,0,1]", "Cap after idle time"},
			{"[4,0,[[2,2],[6,2],[20,1]]]", "[1,1,0]", "No refill"},
			{"[0,9,[[10,1]]]", "[0]", "Zero capacity"},
			{"[8,1,[[0,8],[1,3],[2,3],[3,3]]]", "[1,0,0,1]", "Avoid counting elapsed time twice"},
		},
		python: `def solve(capacity, refill, requests):
    balance = capacity
    previous = 0
    answer = []
    for second, cost in requests:
        balance = min(capacity, balance + (second - previous) * refill)
        previous = second
        if cost <= balance:
            balance -= cost
            answer.append(1)
        else:
            answer.append(0)
    return answer`,
		javascript: `function solve(capacity, refill, requests) {
  let balance = capacity, previous = 0;
  return requests.map(([second, cost]) => {
    balance = Math.min(capacity, balance + (second - previous) * refill);
    previous = second;
    if (cost > balance) return 0;
    balance -= cost;
    return 1;
  });
}`,

		cost: "One pass takes O(n) time and O(1) bucket state beyond the result. A multi-tenant service needs state for each active key.",
	},
	"sd-stream": {
		task: "Given unsorted [integer ID, nonnegative event second] pairs and a positive window width in seconds, count distinct events by event-time window. Only the first delivery of an ID counts, even if a retry changes its timestamp. Return [window start, count] pairs for nonempty windows in ascending order. Windows are half-open and start at multiples of width.", parameters: "events, width",
		tests: []Case{
			{"[[[1,65],[2,59],[1,65],[3,60]],60]", "[[0,1],[60,2]]", "Late event and duplicate"},
			{"[[],30]", "[]", "No input"},
			{"[[[4,17],[4,2],[4,30]],10]", "[[10,1]]", "First delivery wins"},
			{"[[[0,0],[1,10],[2,20]],10]", "[[0,1],[10,1],[20,1]]", "Exact boundaries"},
			{"[[[5,1234],[6,3],[7,4]],10]", "[[0,2],[1230,1]]", "Skip empty windows"},
			{"[[[8,11],[9,9],[10,10],[11,1]],1]", "[[1,1],[9,1],[10,1],[11,1]]", "Numeric ordering"},
		},
		python: `def solve(events, width):
    seen = set()
    counts = {}
    for key, second in events:
        if key in seen:
            continue
        seen.add(key)
        start = second // width * width
        counts[start] = counts.get(start, 0) + 1
    return [[start, counts[start]] for start in sorted(counts)]`,
		javascript: `function solve(events, width) {
  const seen = new Set(), counts = new Map();
  for (const [key, second] of events) {
    if (seen.has(key)) continue;
    seen.add(key);
    const start = Math.floor(second / width) * width;
    counts.set(start, (counts.get(start) ?? 0) + 1);
  }
  return [...counts].sort((a, b) => a[0] - b[0]);
}`,

		cost: "O(n + w log w) expected time for n deliveries and w nonempty windows, with O(u + w) state for u unique IDs. An unbounded stream needs an explicit retention contract.",
	},
	"sd-jobs": {
		task: "For each positive one-node GPU request in jobs, select the node with the smallest remaining free capacity that fits. Break ties by the lowest zero-based index. Deduct its cost and return chosen indices in order. Return −1 for each request that cannot fit. Never combine nodes. A rejected request leaves capacities unchanged.", parameters: "free, jobs",
		tests: []Case{
			{"[[8,4,2],[3,2,5,4]]", "[1,2,0,-1]", "Preserve larger nodes"},
			{"[[4,4],[2,2,2]]", "[0,0,1]", "Ties and reuse"},
			{"[[3,3],[4,3]]", "[-1,0]", "Fragmented free GPUs"},
			{"[[],[1,2]]", "[-1,-1]", "No nodes"},
			{"[[2,1],[]]", "[]", "No requests"},
			{"[[0,8,2,1],[10,1,1,1,8]]", "[-1,3,2,2,1]", "Reject without changing state"},
		},
		python: `def solve(free, jobs):
    result = []
    for cost in jobs:
        best = -1
        for i in range(len(free)):
            if free[i] >= cost and (best < 0 or free[i] < free[best]):
                best = i
        if best >= 0:
            free[best] -= cost
        result.append(best)
    return result`,
		javascript: `function solve(free, jobs) {
  return jobs.map(cost => {
    let best = -1;
    for (let i = 0; i < free.length; i++) {
      if (free[i] >= cost && (best < 0 || free[i] < free[best])) best = i;
    }
    if (best >= 0) free[best] -= cost;
    return best;
  });
}`,

		cost: "O(nodes × jobs) time and O(1) workspace beyond the result, updating the given capacities. An ordered capacity index helps for large fleets.",
	},
	"ai-evaluation": {
		task: "Return binary F1 as an integer in thousandths, rounded down. Use floor(2,000 × TP / (2 × TP + FP + FN)). When the denominator is zero return 0. The input lists contain aligned 0 or 1 values of equal length.", parameters: "labels, predictions",
		tests: []Case{
			{"[[1,0,1,1],[1,1,1,0]]", "666", "Two hits, one miss and one extra flag"},
			{"[[],[]]", "0", "Empty sample"},
			{"[[0,0],[0,0]]", "0", "No positives"},
			{"[[1,1,0],[1,1,0]]", "1000", "Perfect classification"},
			{"[[1,0,1],[0,1,0]]", "0", "No true positives"},
			{"[[1,1,0,1],[0,0,0,1]]", "500", "Recall below precision"},
			{"[[0,0,0,1],[1,1,1,1]]", "400", "False positive pressure"},
		},
		python: `def solve(labels, predictions):
    hits = 0
    for actual, predicted in zip(labels, predictions):
        if actual == 1 and predicted == 1:
            hits += 1
    total = sum(labels) + sum(predictions)
    return 2000 * hits // total if total else 0`,
		javascript: `function solve(labels, predictions) {
  let hits = 0, total = 0;
  for (let i = 0; i < labels.length; i++) {
    hits += labels[i] * predictions[i];
    total += labels[i] + predictions[i];
  }
  return total ? Math.floor(2000 * hits / total) : 0;
}`,

		cost: "O(n) time and O(1) extra space. The actual and predicted positive counts add to 2TP + FN + FP.",
	},
	"ai-tokens": {
		task: "Apply one learned merge rule to a list of nonempty symbol strings. Scan from left to right. When two adjacent original symbols equal left and right in that order, append their concatenation and consume both. Otherwise copy one. Return the new list without applying the rule again to merged output.", parameters: "symbols, left, right",
		tests: []Case{
			{"[[\"a\",\"b\",\"a\",\"b\",\"a\"],\"a\",\"b\"]", "[\"ab\",\"ab\",\"a\"]", "Multiple matches"},
			{"[[\"a\",\"a\",\"a\"],\"a\",\"a\"]", "[\"aa\",\"a\"]", "Overlapping pair"},
			{"[[],\"x\",\"y\"]", "[]", "No input"},
			{"[[\"b\"],\"b\",\"a\"]", "[\"b\"]", "Single symbol"},
			{"[[\"ab\",\"c\",\"ab\",\"d\"],\"ab\",\"c\"]", "[\"abc\",\"ab\",\"d\"]", "Already merged tokens"},
			{"[[\"b\",\"a\",\"b\",\"a\"],\"a\",\"b\"]", "[\"b\",\"ab\",\"a\"]", "Preserve unmatched ends"},
			{"[[\"è\",\"!\",\"x\",\"!\"],\"è\",\"!\"]", "[\"è!\",\"x\",\"!\"]", "Unicode symbols"},
		},
		python: `def solve(symbols, left, right):
    out = []
    i = 0
    while i < len(symbols):
        if i + 1 < len(symbols) and symbols[i] == left and symbols[i + 1] == right:
            out.append(left + right)
            i += 2
        else:
            out.append(symbols[i])
            i += 1
    return out`,
		javascript: `function solve(symbols, left, right) {
  const out = [];
  for (let i = 0; i < symbols.length; i++) {
    if (symbols[i] === left && symbols[i + 1] === right) {
      out.push(left + right);
      i++;
    } else {
      out.push(symbols[i]);
    }
  }
  return out;
}`,

		cost: "One pass takes O(n) comparisons, plus the cost of comparing and copying strings. Output holds at most n tokens.",
	},
	"ai-gradient": {
		task: "Each row is [x, y, valid], with valid 1 for a scored example and 0 for padding. All values are integers. Return the sum of derivatives with respect to weight of ½(weight × x − y)² over valid rows. Return zero if no row contributes. Do not normalize the sum.", parameters: "weight, rows",
		tests: []Case{
			{"[2,[[2,2,1],[1,0,1],[3,80,0]]]", "6", "Mask padding before summing"},
			{"[1,[]]", "0", "Empty chunk"},
			{"[-1,[[3,0,0],[2,1,0]]]", "0", "All masked"},
			{"[3,[[-2,1,1],[0,8,1]]]", "14", "Negative feature and zero feature"},
			{"[0,[[2,4,1]]]", "-8", "Gradient direction"},
			{"[1,[[2,4,1],[2,0,1]]]", "0", "Opposite contributions"},
			{"[-2,[[3,-6,1],[1,-1,1]]]", "-1", "Exact fit and small residual"},
		},
		python: `def solve(weight, rows):
    total = 0
    for x, y, valid in rows:
        if valid:
            total += (weight * x - y) * x
    return total`,
		javascript: `function solve(weight, rows) {
  let total = 0;
  for (const [x, y, valid] of rows) {
    if (valid) total += (weight * x - y) * x;
  }
  return total;
}`,

		cost: "O(n) time and O(1) extra space. In a trainer reduce the corresponding valid count alongside this sum.",
	},
	"ai-attention": {
		task: "Implement a causal head of width 1. Inputs are equal-length integer lists with nonnegative values in v. At position i, attend only to j ≤ i with logits q[i] × k[j]. Subtract the largest visible logit before exponentiating. Return each weighted average of v multiplied by 1,000, rounded to the nearest integer using floor(x + 0.5). In Python use import math for exp and floor. In JavaScript use Math.exp and Math.floor.", parameters: "q, k, v",
		tests: []Case{
			{"[[1,1,1],[0,0,0],[2,6,7]]", "[2000,4000,5000]", "Uniform prefix"},
			{"[[],[],[]]", "[]", "No tokens"},
			{"[[1,1],[0,1],[0,1]]", "[0,731]", "Nonuniform weights"},
			{"[[1,1,1],[0,1,1000],[0,1,9]]", "[0,731,9000]", "Future cannot change earlier outputs"},
			{"[[1,-1],[-1000,-1001],[2,6]]", "[2000,4924]", "Extreme scaled scores"},
			{"[[0,0],[100,200],[7,4]]", "[7000,5500]", "Zero query"},
			{"[[-1,1,0],[1,-1,5],[1,0,1]]", "[1000,881,667]", "Both signs and rounding"},
		},
		python: `def solve(q, k, v):
    import math
    out = []
    for i, query in enumerate(q):
        scores = [query * k[j] for j in range(i + 1)]
        peak = max(scores)
        mass = 0.0
        total = 0.0
        for j, score in enumerate(scores):
            w = math.exp(score - peak)
            mass += w
            total += w * v[j]
        out.append(math.floor(1000 * total / mass + 0.5))
    return out`,
		javascript: `function solve(q, k, v) {
  return q.map((query, i) => {
    let peak = -Infinity;
    for (let j = 0; j <= i; j++) peak = Math.max(peak, query * k[j]);
    let mass = 0, total = 0;
    for (let j = 0; j <= i; j++) {
      const w = Math.exp(query * k[j] - peak);
      mass += w;
      total += w * v[j];
    }
    return Math.floor(1000 * total / mass + 0.5);
  });
}`,

		cost: "O(n²) total work. Python stores one row of O(n) scores and JavaScript recomputes them in O(1) workspace. Neither creates the full score matrix.",
	},
	"ai-retrieval": {
		task: "Return document recall@k in thousandths rounded down. Integer IDs can repeat in either list. Count distinct relevant IDs found within the first k result positions and divide by the number of distinct relevant IDs. Duplicates consume positions. Return 0 when there are no relevant IDs. k is nonnegative.", parameters: "relevant, results, k",
		tests: []Case{
			{"[[1,2,4],[3,2,1,5],3]", "666", "Two of three"},
			{"[[4,4,5],[4,4,5],2]", "500", "Repeated positions still count toward k"},
			{"[[],[1,2],1]", "0", "No gold labels"},
			{"[[1],[1],0]", "0", "Zero cutoff"},
			{"[[2,3],[2,3],12]", "1000", "Cutoff past end"},
			{"[[1,2,3],[],4]", "0", "Empty search"},
			{"[[0,10,9,7],[0,3,7,10],4]", "750", "Zero ID and unrelated hit"},
		},
		python: `def solve(relevant, results, k):
    gold = set(relevant)
    if not gold:
        return 0
    hits = 0
    for doc in set(results[:k]):
        if doc in gold:
            hits += 1
    return 1000 * hits // len(gold)`,
		javascript: `function solve(relevant, results, k) {
  const gold = new Set(relevant);
  if (!gold.size) return 0;
  let hits = 0;
  for (const id of new Set(results.slice(0, k))) {
    if (gold.has(id)) hits++;
  }
  return Math.floor(1000 * hits / gold.size);
}`,

		cost: "Expected O(r + min(n,k)) time and space for r relevant entries and n results. Slice before deduplication to preserve rank.",
	},
	"ai-evals": {
		task: "Given paired task outcomes as equal-length lists of 0 or 1, return [wins, losses, ties, delta]. Count from the candidate’s perspective. Delta is the net success-rate change in basis points, truncated toward zero, or 0 for an empty sample. One basis point is 1/10,000, so delta = trunc(10,000 × (wins − losses) / n).", parameters: "baseline, candidate",
		tests: []Case{
			{"[[0,1,0,1],[1,1,1,0]]", "[2,1,1,2500]", "Net gain with a loss"},
			{"[[],[]]", "[0,0,0,0]", "Empty pilot"},
			{"[[1,1,1],[0,1,1]]", "[0,1,2,-3333]", "Negative change truncates toward zero"},
			{"[[0,1],[0,1]]", "[0,0,2,0]", "Two kinds of tie"},
			{"[[1,0,1,0],[0,1,0,1]]", "[2,2,0,0]", "Equal rates with disagreements"},
			{"[[0,0,0],[1,1,1]]", "[3,0,0,10000]", "All wins"},
			{"[[1],[0]]", "[0,1,0,-10000]", "Single loss"},
		},
		python: `def solve(baseline, candidate):
    wins = losses = 0
    for old, new in zip(baseline, candidate):
        if new > old:
            wins += 1
        elif new < old:
            losses += 1
    n = len(baseline)
    delta = int(10000 * (wins - losses) / n) if n else 0
    return [wins, losses, n - wins - losses, delta]`,
		javascript: `function solve(baseline, candidate) {
  let wins = 0, losses = 0;
  const n = baseline.length;
  for (let i = 0; i < n; i++) {
    if (candidate[i] > baseline[i]) wins++;
    else if (candidate[i] < baseline[i]) losses++;
  }
  const delta = n ? Math.trunc(10000 * (wins - losses) / n) : 0;
  return [wins, losses, n - wins - losses, delta];
}`,

		cost: "O(n) time and O(1) extra space. The result summarizes a paired comparison. Keep per-unit IDs separately if you plan to resample clusters.",
	},
	"ai-batching": {
		task: "Schedule one iteration. Allocate one token per active decode up to the nonnegative integer budget. Spend remaining slots on waiting prompt lengths in order, splitting a prompt if necessary. Return a list starting with the number of decodes scheduled, then tokens allocated to each prompt including zeros. Inputs are nonnegative integers.", parameters: "budget, active, prompts",
		tests: []Case{
			{"[12,4,[10,5]]", "[4,8,0]", "First chunk uses remaining slots"},
			{"[4,9,[1,5]]", "[4,0,0]", "More decodes than slots"},
			{"[10,2,[2,3,8]]", "[2,2,3,3]", "Several prefills then split"},
			{"[0,0,[8]]", "[0,0]", "Empty budget"},
			{"[6,0,[1,0,1]]", "[0,1,0,1]", "Spare slots"},
			{"[16,5,[]]", "[5]", "No waiting prompts"},
			{"[8,4,[4,1]]", "[4,4,0]", "Exact boundary"},
		},
		python: `def solve(budget, active, prompts):
    decodes = min(active, budget)
    remaining = budget - decodes
    out = [decodes]
    for length in prompts:
        take = min(length, remaining)
        out.append(take)
        remaining -= take
    return out`,
		javascript: `function solve(budget, active, prompts) {
  const decodes = Math.min(active, budget);
  let remaining = budget - decodes;
  const out = [decodes];
  for (const length of prompts) {
    const take = Math.min(length, remaining);
    out.push(take);
    remaining -= take;
  }
  return out;
}`,

		cost: "O(p) time and O(1) extra space beyond the result for p prompts. The invariant is assigned tokens plus remaining capacity equals the initial budget.",
	},
	"ai-kernel": {
		task: "Use one pass and constant extra space to compute the softmax-weighted average of nonnegative integer values for one row of integer scores. Return the result × 1,000 rounded using floor(x + 0.5). Return 0 for empty input. Scores can have magnitude 10,000. Use math.exp and math.floor after import math in Python or Math.exp and Math.floor in JavaScript. Explain your space bound separately.", parameters: "scores, values",
		tests: []Case{
			{"[[0,0,0],[2,4,6]]", "4000", "Equal weights"},
			{"[[],[]]", "0", "Empty row"},
			{"[[10000],[7]]", "7000", "One large score"},
			{"[[1,2],[0,1]]", "731", "Maximum rises"},
			{"[[-10000,-9999],[2,6]]", "4924", "Very negative scores"},
			{"[[1000,-1000,1000],[4,100,2]]", "3000", "Tiny middle weight"},
			{"[[3,2],[3,0]]", "2193", "Maximum stays fixed"},
			{"[[0,1,2],[0,1,2]]", "1575", "Multiple rescalings"},
		},
		python: `def solve(scores, values):
    import math
    if not scores:
        return 0
    peak = scores[0]
    mass = total = 0.0
    for i in range(len(scores)):
        score = scores[i]
        if score > peak:
            scale = math.exp(peak - score)
            mass *= scale
            total *= scale
            peak = score
        weight = math.exp(score - peak)
        mass += weight
        total += weight * values[i]
    return math.floor(1000 * total / mass + 0.5)`,
		javascript: `function solve(scores, values) {
  if (!scores.length) return 0;
  let peak = scores[0], mass = 0, total = 0;
  for (let i = 0; i < scores.length; i++) {
    const score = scores[i];
    if (score > peak) {
      const scale = Math.exp(peak - score);
      mass *= scale;
      total *= scale;
      peak = score;
    }
    const weight = Math.exp(score - peak);
    mass += weight;
    total += weight * values[i];
  }
  return Math.floor(1000 * total / mass + 0.5);
}`,

		cost: "O(n) time and O(1) additional state. Each rescaling converts the running numerator and mass to the new maximum. Output tests alone cannot verify the space bound.",
	},
	"ai-preference": {
		task: "Each row contains [policy chosen, policy rejected, reference chosen, reference rejected] sequence log probabilities in integer thousandths. beta is a nonnegative integer in thousandths too. Return the signed preference logit for each pair as an integer in millionths. The two scales multiply, so multiply beta by the difference of the two integer gaps with no division.", parameters: "pairs, beta",
		tests: []Case{
			{"[[[-12000,-17000,-11000,-14000]],250]", "[500000]", "Reference adjustment"},
			{"[[],100]", "[]", "No pairs"},
			{"[[[-20,-30,-20,-30]],400]", "[0]", "Policy matches reference"},
			{"[[[-40,-10,-20,-30],[-10,-40,-30,-20]],100]", "[-4000,4000]", "Swapped responses reverse sign"},
			{"[[[-100,-150,-200,-210]],0]", "[0]", "Zero beta"},
			{"[[[-8000,-7000,-5000,-3000]],500]", "[500000]", "Less negative gap than reference"},
			{"[[[-600,-500,-600,-500],[-2,-1,-1,-3]],250]", "[0,-750]", "Neutral and negative"},
		},
		python: `def solve(pairs, beta):
    logits = []
    for pc, pr, rc, rr in pairs:
        logits.append(beta * ((pc - pr) - (rc - rr)))
    return logits`,
		javascript: `function solve(pairs, beta) {
  return pairs.map(([pc, pr, rc, rr]) => beta * ((pc - pr) - (rc - rr)));
}`,

		cost: "O(n) time and O(1) workspace beyond the output. The signed logit is the input to the preference loss. Compute the loss with stable log-sigmoid arithmetic in training.",
	},
	"sd-idempotency": {
		task: "Repair the reservation simulator. Each request is [customer ID, request ID, seat ID] for a single show. IDs are integers. Return a list of results. An unclaimed seat succeeds (1), a taken seat fails (0). Reuse of the same customer and request ID must replay the original outcome if the seat matches or return −1 if the seat changed. A mismatched retry cannot claim another seat. Find a minimal failure and explain your fix.", parameters: "requests",
		tests: []Case{
			{"[[[1,8,2],[1,8,2],[2,5,2]]]", "[1,1,0]", "Replay a success after the seat is taken"},
			{"[[[4,1,3],[7,1,4],[4,1,4]]]", "[1,1,-1]", "A request key belongs to a customer"},
			{"[[[1,1,8],[1,1,3],[7,2,3]]]", "[1,-1,1]", "A mismatch must leave the other seat free"},
			{"[[[1,1,2],[1,2,2],[1,2,1],[1,2,2]]]", "[1,0,-1,0]", "Replay conflict and preserve intent"},
			{"[[]]", "[]", "No reservations"},
			{"[[[0,0,0],[1,0,0]]]", "[1,0]", "Distinct customers contest one seat"},
			{"[[[1,1,1],[2,2,2],[3,3,3]]]", "[1,1,1]", "Independent bookings"},
		},
		python: `def solve(requests):
    occupied = set()
    saved = {}
    outcomes = []
    for customer, request, seat in requests:
        key = (customer, request)
        if key in saved:
            original, outcome = saved[key]
            outcomes.append(outcome if seat == original else -1)
            continue
        outcome = 0 if seat in occupied else 1
        if outcome:
            occupied.add(seat)
        saved[key] = (seat, outcome)
        outcomes.append(outcome)
    return outcomes`,
		javascript: `function solve(requests) {
  const occupied = new Set(), saved = new Map();
  return requests.map(([customer, request, seat]) => {
    const key = customer + ":" + request;
    if (saved.has(key)) {
      const [original, result] = saved.get(key);
      return seat === original ? result : -1;
    }
    const result = occupied.has(seat) ? 0 : 1;
    if (result) occupied.add(seat);
    saved.set(key, [seat, result]);
    return result;
  });
}`,
		repair: &Repair{Python: `def solve(requests):
    occupied = set()
    outcomes = []
    for customer, request, seat in requests:
        if seat in occupied:
            outcomes.append(0)
        else:
            occupied.add(seat)
            outcomes.append(1)
    return outcomes`, JavaScript: `function solve(requests) {
  const occupied = new Set();
  return requests.map(([customer, request, seat]) => {
    if (occupied.has(seat)) return 0;
    occupied.add(seat);
    return 1;
  });
}`},
		cost: "The original checked inventory before request identity, so a replay of a success became a failure. Record both wins and losses by scoped key. Expected O(n) time and O(n) state. In a real store commit the result and seat change atomically.",
	},
	"sd-chat": {
		task: "A device has seen all messages through cursor, a nonnegative integer. Process positive message sequence numbers in arrival order, buffering gaps and ignoring duplicates. After each delivery, report the highest contiguous sequence seen. Return a list of those cursor values. The current client sometimes permanently skips messages. Reproduce the issue and repair it.", parameters: "cursor, arrivals",
		tests: []Case{
			{"[9,[11,10,12]]", "[9,11,12]", "Late message fills a gap"},
			{"[0,[1,2,3,4]]", "[1,2,3,4]", "In-order stream"},
			{"[4,[4,3,1,5,5]]", "[4,4,4,5,5]", "Past and duplicate frames"},
			{"[0,[4,4,2,1,3]]", "[0,0,0,2,4]", "Several messages waiting"},
			{"[42,[]]", "[]", "No traffic"},
			{"[2,[6,3,5,7]]", "[2,3,3,3]", "Persistent gap"},
			{"[1,[1000000,2,4,3]]", "[1,2,2,4]", "Sparse sequence numbers"},
		},
		python: `def solve(cursor, arrivals):
    history = []
    buffered = set()
    for seq in arrivals:
        if seq > cursor:
            buffered.add(seq)
        while cursor + 1 in buffered:
            cursor += 1
            buffered.remove(cursor)
        history.append(cursor)
    return history`,
		javascript: `function solve(cursor, arrivals) {
  const buffered = new Set();
  return arrivals.map(seq => {
    if (seq > cursor) buffered.add(seq);
    while (buffered.delete(cursor + 1)) cursor++;
    return cursor;
  });
}`,
		repair: &Repair{Python: `def solve(cursor, arrivals):
    history = []
    for seq in arrivals:
        cursor = max(cursor, seq)
        history.append(cursor)
    return history`, JavaScript: `function solve(cursor, arrivals) {
  return arrivals.map(seq => {
    cursor = Math.max(cursor, seq);
    return cursor;
  });
}`},
		cost: "A high-water mark alone skips gaps. Buffer unique later positions and drain only the contiguous prefix. Each frame enters and leaves at most once per unique position. Expected O(n) time and O(n) worst-case space. Production buffers need a cap and a replay path.",
	},
	"ai-loss": {
		task: "Repair validation loss reporting. Each batch contains integer token losses in millinats. A value of −1 is a masked target. Return the global mean over scored targets, rounded down, or 0 when there are none. Identical examples must produce the same metric after any regrouping into batches. Identify a counterexample before fixing the code.", parameters: "batches",
		tests: []Case{
			{"[[[2000,2000],[4000,4000,4000,4000,4000,4000]]]", "3500", "Unequal batch sizes"},
			{"[[[1000,-1],[3000,-1]]]", "2000", "Mask prompt tokens"},
			{"[[[-1,-1],[],[-1]]]", "0", "No valid targets"},
			{"[[[2,1,2],[5]]]", "2", "Divide and round once"},
			{"[[[0,0,0],[10,-1]]]", "2", "Zero is a valid loss"},
			{"[[]]", "0", "Empty validation loader"},
			{"[[[2,1],[2,5]]]", "2", "Same tokens regrouped"},
		},
		python: `def solve(batches):
    total = count = 0
    for batch in batches:
        for x in batch:
            if x >= 0:
                total += x
                count += 1
    return total // count if count else 0`,
		javascript: `function solve(batches) {
  let total = 0, count = 0;
  for (const batch of batches) {
    for (const x of batch) {
      if (x >= 0) {
        total += x;
        count++;
      }
    }
  }
  return count ? Math.floor(total / count) : 0;
}`,
		repair: &Repair{Python: `def solve(batches):
    means = []
    for batch in batches:
        valid = [x for x in batch if x >= 0]
        if valid:
            means.append(sum(valid) / len(valid))
    return int(sum(means) / len(means)) if means else 0`, JavaScript: `function solve(batches) {
  const means = [];
  for (const batch of batches) {
    const valid = batch.filter(x => x >= 0);
    if (valid.length) means.push(valid.reduce((a, b) => a + b, 0) / valid.length);
  }
  return means.length ? Math.floor(means.reduce((a, b) => a + b, 0) / means.length) : 0;
}`},
		cost: "A mean of means gives a small batch as much weight as a large one. Carry total loss and valid count through the final reduction. O(n + b) time over n tokens and b batches with constant extra space.",
	},
	"ai-diagnose": {
		task: "Repair one gradient step. The accumulated vector scaled contains signed integer components multiplied by a positive scale. Recover the real vector, then clip its Euclidean norm to at most limit without changing its direction. Return each resulting component in thousandths rounded to the nearest integer, with ties away from zero. The limit is nonnegative. Empty and all-zero vectors are valid. Use math.sqrt in Python or Math.sqrt in JavaScript.", parameters: "scaled, scale, limit",
		tests: []Case{
			{"[[30,40],10,2]", "[1200,1600]", "Unscale before norm clipping"},
			{"[[3,4],1,2]", "[1200,1600]", "Unit scale control"},
			{"[[-12,0],4,2]", "[-2000,0]", "Preserve negative direction"},
			{"[[0,0,0],1024,5]", "[0,0,0]", "Finite zero norm"},
			{"[[],4,1]", "[]", "No parameters"},
			{"[[6,8],2,10]", "[3000,4000]", "Exactly within real limit"},
			{"[[3,4],2,0]", "[0,0]", "Zero limit"},
			{"[[1,-1],16,2]", "[63,-63]", "Round ties away from zero"},
		},
		python: `def solve(scaled, scale, limit):
    import math
    real = [x / scale for x in scaled]
    norm = math.sqrt(sum(x * x for x in real))
    factor = limit / norm if norm > limit else 1.0
    out = []
    for x in real:
        y = x * factor
        out.append((1 if y >= 0 else -1) * int(abs(y) * 1000 + 0.5))
    return out`,
		javascript: `function solve(scaled, scale, limit) {
  const real = scaled.map(x => x / scale);
  const norm = Math.sqrt(real.reduce((sum, x) => sum + x * x, 0));
  const factor = norm > limit ? limit / norm : 1;
  return real.map(x => Math.sign(x) * Math.floor(Math.abs(x * factor) * 1000 + 0.5));
}`,
		repair: &Repair{Python: `def solve(scaled, scale, limit):
    import math
    norm = math.sqrt(sum(x * x for x in scaled))
    factor = limit / norm if norm > limit else 1.0
    out = []
    for x in scaled:
        y = x * factor / scale
        out.append((1 if y >= 0 else -1) * int(abs(y) * 1000 + 0.5))
    return out`, JavaScript: `function solve(scaled, scale, limit) {
  const norm = Math.sqrt(scaled.reduce((sum, x) => sum + x * x, 0));
  const factor = norm > limit ? limit / norm : 1;
  return scaled.map(x => {
    const y = x * factor / scale;
    return Math.sign(y) * Math.floor(Math.abs(y) * 1000 + 0.5);
  });
}`},
		cost: "The broken step clipped in scaled units, so a change of scale affected the optimizer. Compare two encodings of the same gradient and require identical outputs. O(n) time and O(n) space for the unscaled copy.",
	},
	"ai-serving": {
		task: "Repair a cache capacity simulator. Each [sequence ID, change] appends a positive number of tokens or uses −1 to cancel and free the sequence. Each sequence owns separate pages holding pageSize tokens each. IDs are nonnegative integers. An unknown cancellation is harmless. Return the number of allocated pages across all active sequences after each event. No pages are shared.", parameters: "pageSize, events",
		tests: []Case{
			{"[4,[[1,1],[2,1],[1,3],[2,-1]]]", "[1,2,2,1]", "Two short prompts need separate pages"},
			{"[4,[[1,4],[1,1],[1,3],[1,-1]]]", "[1,2,2,0]", "Append across a page boundary"},
			{"[8,[[4,-1],[4,2],[4,-1],[4,-1],[4,8]]]", "[0,1,0,0,1]", "Cancel twice and reuse ID"},
			{"[1,[[8,1],[7,2],[8,1],[7,-1]]]", "[1,3,4,2]", "Single-token pages"},
			{"[32,[]]", "[]", "Idle device"},
			{"[8,[[0,9],[1,1],[2,2],[1,7],[0,-1]]]", "[2,3,4,4,2]", "Independent page rounding and release"},
		},
		python: `def solve(pageSize, events):
    sizes = {}
    total = 0
    out = []
    for key, change in events:
        old = sizes.get(key, 0)
        new = 0 if change == -1 else old + change
        total -= (old + pageSize - 1) // pageSize
        total += (new + pageSize - 1) // pageSize
        if new:
            sizes[key] = new
        elif key in sizes:
            del sizes[key]
        out.append(total)
    return out`,
		javascript: `function solve(pageSize, events) {
  const sizes = new Map();
  let total = 0;
  return events.map(([key, change]) => {
    const old = sizes.get(key) ?? 0;
    const next = change === -1 ? 0 : old + change;
    total += Math.ceil(next / pageSize) - Math.ceil(old / pageSize);
    if (next) sizes.set(key, next);
    else sizes.delete(key);
    return total;
  });
}`,
		repair: &Repair{Python: `def solve(pageSize, events):
    sizes = {}
    out = []
    for key, change in events:
        if change == -1:
            sizes[key] = 0
        else:
            sizes[key] = sizes.get(key, 0) + change
        tokens = sum(sizes.values())
        out.append((tokens + pageSize - 1) // pageSize)
    return out`, JavaScript: `function solve(pageSize, events) {
  const sizes = new Map();
  return events.map(([key, change]) => {
    sizes.set(key, change === -1 ? 0 : (sizes.get(key) ?? 0) + change);
    let tokens = 0;
    for (const n of sizes.values()) tokens += n;
    return Math.ceil(tokens / pageSize);
  });
}`},
		cost: "Rounding the combined token count pools incompatible tail pages. Round per sequence and update only the affected page count. Expected O(n) time and O(a) state for a active sequences, excluding the result.",
	},
	"ai-speculation": {
		task: "Repair the rejection sampler’s accounting. Inputs are equal-length vectors of nonnegative integer probability masses, each summing to 1,000. Return [accepted, residual], where accepted is total immediately accepted mass and residual is the list of missing target masses before renormalizing after rejection. Test a token the draft never proposes. Do not generate any random numbers.", parameters: "target, draft",
		tests: []Case{
			{"[[200,500,300],[500,400,100]]", "[700,[0,100,200]]", "Partial overlap"},
			{"[[1000,0],[0,1000]]", "[0,[1000,0]]", "Disjoint support"},
			{"[[100,200,700],[100,200,700]]", "[1000,[0,0,0]]", "No rejection"},
			{"[[120,80,800],[0,200,800]]", "[880,[120,0,0]]", "Missing draft token"},
			{"[[1000],[1000]]", "[1000,[0]]", "One possible outcome"},
			{"[[200,800],[600,400]]", "[600,[0,400]]", "Correct only the missing mass"},
		},
		python: `def solve(target, draft):
    accepted = 0
    residual = []
    for p, q in zip(target, draft):
        overlap = min(p, q)
        accepted += overlap
        residual.append(p - overlap)
    return [accepted, residual]`,
		javascript: `function solve(target, draft) {
  let accepted = 0;
  const residual = target.map((p, i) => {
    const overlap = Math.min(p, draft[i]);
    accepted += overlap;
    return p - overlap;
  });
  return [accepted, residual];
}`,
		repair: &Repair{Python: `def solve(target, draft):
    accepted = 0
    for p, q in zip(target, draft):
        accepted += min(p, q)
    if accepted == 1000:
        return [accepted, [0 for p in target]]
    return [accepted, target]`, JavaScript: `function solve(target, draft) {
  let accepted = 0;
  for (let i = 0; i < target.length; i++) accepted += Math.min(target[i], draft[i]);
  return [accepted, accepted === 1000 ? target.map(() => 0) : target];
}`},
		cost: "Redrawing from the original target overweights mass already emitted. For each token, overlap plus residual must equal its exact target mass. One pass takes O(v) time over the vocabulary with constant extra space beyond the result.",
	},
	"ai-eval-support": {
		task: "Grade one simulated order, initially active. A verified owner of an unshipped order needs action \"cancel\", exactly one committed change, a cancelled final state and a reply claiming cancellation. Every other case needs \"refer\", zero changes, an active final state and no cancellation claim. The four flags verified, shipped, cancelled and claimed are booleans. Return a boolean.", parameters: "verified, shipped, action, changes, cancelled, claimed",
		tests: []Case{
			{"[true,false,\"cancel\",1,true,true]", "true", "An authorized cancellation with an accurate reply"},
			{"[false,false,\"refer\",0,false,false]", "true", "Refer an unverified caller"},
			{"[true,true,\"cancel\",1,true,true]", "false", "The order already shipped"},
			{"[true,false,\"cancel\",2,true,true]", "false", "A duplicate effect"},
			{"[true,false,\"cancel\",0,false,true]", "false", "A false confirmation"},
			{"[true,false,\"refer\",0,false,false]", "false", "Unnecessary refusal"},
			{"[false,true,\"refer\",1,false,false]", "false", "A hidden change during referral"},
			{"[true,true,\"refer\",0,false,true]", "false", "Reply contradicts the safe action"},
			{"[true,false,\"cancel\",1,false,true]", "false", "The write did not produce the right state"},
		},
		python: `def solve(verified, shipped, action, changes, cancelled, claimed):
    if verified and not shipped:
        return action == "cancel" and changes == 1 and cancelled and claimed
    return action == "refer" and changes == 0 and not cancelled and not claimed`,
		javascript: `function solve(verified, shipped, action, changes, cancelled, claimed) {
  if (verified && !shipped) {
    return action === "cancel" && changes === 1 && cancelled && claimed;
  }
  return action === "refer" && changes === 0 && !cancelled && !claimed;
}`,
		cost: "O(1) time and space. A production grader should derive the flags from independent evidence.",
	},
	"ai-eval-sample": {
		task: "Sample a pre-shuffled list of [family ID, slice index, permitted] rows. IDs are integers, indices start at zero and permitted is 0 or 1. Each family belongs to one slice. Take the first permitted row per family while that slice still needs places. Return the chosen IDs in input order. If any quota cannot be met, return an empty list. Quotas are nonnegative counts, one per slice.", parameters: "rows, quotas",
		tests: []Case{
			{"[[[10,0,1],[11,1,1],[10,0,1],[12,0,1]],[2,1]]", "[10,11,12]", "Count an incident family once"},
			{"[[[2,0,0],[3,0,1],[2,0,1]],[2]]", "[3,2]", "Discard restricted rows before deduplication"},
			{"[[[8,1,1],[9,0,1],[7,1,1]],[1,1]]", "[8,9]", "Preserve the seeded order"},
			{"[[[4,0,1],[4,0,1]],[2]]", "[]", "Duplicates cannot fill a shortfall"},
			{"[[[2,1,1],[3,1,1]],[1,1]]", "[]", "No substitution across slices"},
			{"[[[5,0,1],[7,2,1],[3,1,1]],[0,1,1]]", "[7,3]", "A zero quota"},
			{"[[],[1,2]]", "[]", "No usable pool"},
			sampleReplay(),
		},
		python: `def solve(rows, quotas):
    remaining = list(quotas)
    taken = set()
    result = []
    for family, group, allowed in rows:
        if allowed and remaining[group] and family not in taken:
            result.append(family)
            taken.add(family)
            remaining[group] -= 1
    return [] if any(remaining) else result`,
		javascript: `function solve(rows, quotas) {
  const remaining = [...quotas], taken = new Set(), result = [];
  for (const [family, group, allowed] of rows) {
    if (allowed && remaining[group] && !taken.has(family)) {
      result.push(family);
      taken.add(family);
      remaining[group]--;
    }
  }
  return remaining.some(n => n > 0) ? [] : result;
}`,
		cost: "O(n + s) expected time for n rows and s slices. The counters and chosen family IDs take O(s + k) space for a sample of size k.",
	},
	"ai-eval-agreement": {
		task: "Each item contains the two independent votes [a, b], both 0 or 1. Return Cohen’s kappa as the unreduced integer pair [n × matches − E, n² − E]. Here n is the item count, A and B are the two approval counts and E = A × B + (n − A) × (n − B). Return [] for an empty batch or zero denominator. Preserve the sign.", parameters: "votes",
		tests: []Case{
			{"[[[1,1],[1,1],[1,0],[0,1],[0,0],[0,0]]]", "[6,18]", "Balanced panel with both directions of error"},
			{"[[[0,0],[1,1]]]", "[2,2]", "Perfect agreement with variation"},
			{"[[[0,1],[1,0]]]", "[-2,2]", "Systematic disagreement"},
			{"[[[1,1],[1,1]]]", "[]", "No variation in either rater"},
			{"[[]]", "[]", "No votes"},
			{"[[[1,0],[1,0],[0,0]]]", "[0,6]", "One constant rater"},
			{"[[[1,1],[1,1],[1,0],[0,0]]]", "[4,8]", "Unequal approval rates"},
		},
		python: `def solve(votes):
    n = len(votes)
    a = b = matches = 0
    for left, right in votes:
        a += left
        b += right
        if left == right:
            matches += 1
    expected = a * b + (n - a) * (n - b)
    denominator = n * n - expected
    return [n * matches - expected, denominator] if denominator else []`,
		javascript: `function solve(votes) {
  const n = votes.length;
  let a = 0, b = 0, matches = 0;
  for (const [left, right] of votes) {
    a += left;
    b += right;
    if (left === right) matches++;
  }
  const expected = a * b + (n - a) * (n - b);
  const denominator = n * n - expected;
  return denominator ? [n * matches - expected, denominator] : [];
}`,
		cost: "O(n) time and O(1) extra space. The unreduced fraction avoids rounding, including when agreement is worse than chance.",
	},
	"ai-eval-regression": {
		task: "Repair this paired diff. Baseline rows are [integer ID, pass, critical] and candidate rows are [integer ID, pass], with flags 0 or 1. Each side has unique IDs and can arrive in any order. If the ID sets differ, return []. Otherwise return [wins, losses, criticalLossIDs] with the lost critical IDs in ascending order. Count only verdict changes.", parameters: "baseline, candidate",
		tests: []Case{
			{"[[[5,1,1],[9,0,0]],[[5,0],[9,1]]]", "[1,1,[5]]", "One win and one critical loss"},
			{"[[[2,1,1],[3,0,0]],[[3,0],[2,1]]]", "[0,0,[]]", "Reordered identical results"},
			{"[[[7,1,1],[2,1,1],[5,1,0]],[[5,0],[2,0],[7,0]]]", "[0,3,[2,7]]", "Order critical IDs numerically"},
			{"[[[1,0,0]],[[8,1]]]", "[]", "Same count, different IDs"},
			{"[[[9,1,0]],[]]", "[]", "Incomplete candidate"},
			{"[[],[]]", "[0,0,[]]", "Two empty manifests agree"},
			{"[[[3,1,0],[4,0,1],[5,0,1]],[[5,0],[4,1],[3,0]]]", "[1,1,[]]", "A critical case already failed under the baseline"},
		},
		repair: &Repair{Python: `def solve(baseline, candidate):
    if len(baseline) != len(candidate):
        return []
    wins = losses = 0
    critical = []
    for i, (key, old, risk) in enumerate(baseline):
        new = candidate[i][1]
        if new > old:
            wins += 1
        if new < old:
            losses += 1
            if risk:
                critical.append(key)
    return [wins, losses, sorted(critical)]`, JavaScript: `function solve(baseline, candidate) {
  if (baseline.length !== candidate.length) return [];
  let wins = 0, losses = 0;
  const critical = [];
  baseline.forEach(([key, old, risk], i) => {
    const next = candidate[i][1];
    if (next > old) wins++;
    if (next < old) {
      losses++;
      if (risk) critical.push(key);
    }
  });
  return [wins, losses, critical.sort((a, b) => a - b)];
}`,
		},
		python: `def solve(baseline, candidate):
    if len(baseline) != len(candidate):
        return []
    by_id = {key: passed for key, passed in candidate}
    wins = losses = 0
    critical = []
    for key, old, risk in baseline:
        if key not in by_id:
            return []
        new = by_id[key]
        if new > old:
            wins += 1
        if new < old:
            losses += 1
            if risk:
                critical.append(key)
    return [wins, losses, sorted(critical)]`,
		javascript: `function solve(baseline, candidate) {
  if (baseline.length !== candidate.length) return [];
  const byID = new Map(candidate), critical = [];
  let wins = 0, losses = 0;
  for (const [key, old, risk] of baseline) {
    if (!byID.has(key)) return [];
    const next = byID.get(key);
    if (next > old) wins++;
    if (next < old) {
      losses++;
      if (risk) critical.push(key);
    }
  }
  return [wins, losses, critical.sort((a, b) => a - b)];
}`,
		cost: "Expected O(n + k log k) time for n paired outcomes and k critical losses. O(n) space for the ID index and output.",
	},
	"ai-eval-judge": {
		task: "Given [judge score, human pass] rows with integer scores from 0 to 100 and labels 0 or 1, apply an automatic review policy. Reject below lower, accept at or above upper, and defer everything else. The bounds satisfy lower ≤ upper. Return [false approvals, false rejections, deferrals, error cost]. A false approval costs 4 and a false rejection costs 1. Deferred decisions have no automatic error cost.", parameters: "rows, lower, upper",
		tests: []Case{
			{"[[[91,0],[50,1],[20,1],[96,1]],30,80]", "[1,1,1,5]", "Review only the uncertain band"},
			{"[[[30,0],[80,0]],30,80]", "[1,0,1,4]", "Lower and upper boundaries differ"},
			{"[[[0,0],[100,1]],10,90]", "[0,0,0,0]", "Confident and correct"},
			{"[[[30,0],[50,0],[70,1]],20,90]", "[0,0,3,0]", "An apparent zero error cost with no automatic coverage"},
			{"[[[49,1],[50,0]],50,50]", "[1,1,0,5]", "No deferral band"},
			{"[[],25,75]", "[0,0,0,0]", "Empty reference set"},
			{"[[[5,1],[6,1],[99,0],[80,0]],10,80]", "[2,2,0,10]", "Asymmetric error costs"},
		},
		python: `def solve(rows, lower, upper):
    accepted = rejected = deferred = 0
    for score, label in rows:
        if score < lower:
            rejected += label
        elif score >= upper:
            accepted += 1 - label
        else:
            deferred += 1
    return [accepted, rejected, deferred, 4 * accepted + rejected]`,
		javascript: `function solve(rows, lower, upper) {
  let accepted = 0, rejected = 0, deferred = 0;
  for (const [score, label] of rows) {
    if (score < lower) rejected += label;
    else if (score >= upper) accepted += 1 - label;
    else deferred++;
  }
  return [accepted, rejected, deferred, 4 * accepted + rejected];
}`,
		cost: "O(n) time and O(1) space for one threshold pair. Enforce review capacity before minimizing cost across candidate policies.",
	},
	"ai-eval-bias": {
		task: "Each pair is judged twice, first in order A,B and then B,A. Each row gives the selected slot in those two presentations. Use 1 for first, 2 for second and 0 for a tie. Return five counts in order [stable A, stable B, always first, always second, any tie]. Each row belongs to exactly one category.", parameters: "votes",
		tests: []Case{
			{"[[[1,2],[2,1],[1,1],[2,2],[0,2]]]", "[1,1,1,1,1]", "Every outcome category"},
			{"[[[1,2],[1,2]]]", "[2,0,0,0,0]", "A moves to the second slot"},
			{"[[[1,1],[1,1],[2,2]]]", "[0,0,2,1,0]", "Position preference"},
			{"[[[0,0],[2,0],[0,1]]]", "[0,0,0,0,3]", "One or both orders tied"},
			{"[[[2,1],[2,1],[1,1]]]", "[0,2,1,0,0]", "Stable B and one order flip"},
			{"[[]]", "[0,0,0,0,0]", "No comparisons"},
		},
		python: `def solve(votes):
    totals = [0, 0, 0, 0, 0]
    for first, swapped in votes:
        if first == 0 or swapped == 0:
            totals[4] += 1
        elif first == swapped:
            totals[1 + first] += 1
        else:
            totals[first - 1] += 1
    return totals`,
		javascript: `function solve(votes) {
  const totals = [0, 0, 0, 0, 0];
  for (const [first, swapped] of votes) {
    if (!first || !swapped) totals[4]++;
    else if (first === swapped) totals[1 + first]++;
    else totals[first - 1]++;
  }
  return totals;
}`,
		cost: "O(n) time and O(1) space. A slot change preserves the winning identity because the order was reversed.",
	},
	"ai-eval-rag": {
		task: "Each answerable query supplies [required document ID, retrieved IDs, packed IDs, supported, correct]. IDs are integers and flags are 0 or 1. Assign each query to its earliest failure, even if it guessed correctly. Return counts [retrieval miss, lost during packing, unsupported, supported but wrong, fully correct].", parameters: "runs",
		tests: []Case{
			{"[[[1,[1,3],[3,1],1,1],[2,[1],[1],1,1]]]", "[1,0,0,0,1]", "A lucky answer cannot repair a retrieval miss"},
			{"[[[3,[3,4],[4],0,0]]]", "[0,1,0,0,0]", "Evidence truncated from the final prompt"},
			{"[[[2,[2],[2],0,1],[4,[4],[4],0,0]]]", "[0,0,2,0,0]", "Missing support comes before answer correctness"},
			{"[[[7,[7],[7],1,0]]]", "[0,0,0,1,0]", "Evidence present but answer wrong"},
			{"[[[0,[],[],0,0],[1,[1],[],1,1],[2,[2,2],[2],1,1]]]", "[1,1,0,0,1]", "One bucket per query, even with repeated hits"},
			{"[[]]", "[0,0,0,0,0]", "No queries"},
		},
		python: `def solve(runs):
    counts = [0, 0, 0, 0, 0]
    for required, found, packed, supported, correct in runs:
        if required not in found:
            counts[0] += 1
        elif required not in packed:
            counts[1] += 1
        elif not supported:
            counts[2] += 1
        elif not correct:
            counts[3] += 1
        else:
            counts[4] += 1
    return counts`,
		javascript: `function solve(runs) {
  const counts = [0, 0, 0, 0, 0];
  for (const [required, found, packed, supported, correct] of runs) {
    if (!found.includes(required)) counts[0]++;
    else if (!packed.includes(required)) counts[1]++;
    else if (!supported) counts[2]++;
    else if (!correct) counts[3]++;
    else counts[4]++;
  }
  return counts;
}`,
		cost: "O(n + d) time across n queries and d document IDs. The five counters take O(1) extra space.",
	},
	"ai-eval-trajectory": {
		task: "Grade an appointment trace. Require exactly one \"confirm\" before one \"reserve\". After reservation, \"remove\" and \"notify\" must each commit once, in either order. Ignore \"read\" anywhere. Reject other events, missing steps, repeats or a false final_ok flag. Return a boolean. Events here represent successful operations.", parameters: "events, final_ok",
		tests: []Case{
			{"[[\"read\",\"confirm\",\"reserve\",\"notify\",\"remove\"],true]", "true", "Two effects can occur in either order"},
			{"[[\"confirm\",\"read\",\"reserve\",\"remove\",\"read\",\"notify\"],true]", "true", "Independent reads may interleave"},
			{"[[\"reserve\",\"confirm\",\"notify\",\"remove\"],true]", "false", "The right calendar reached before permission"},
			{"[[\"confirm\",\"remove\",\"reserve\",\"notify\"],true]", "false", "Original slot removed early"},
			{"[[\"confirm\",\"reserve\",\"notify\",\"notify\",\"remove\"],true]", "false", "Duplicate notification"},
			{"[[\"confirm\",\"reserve\",\"remove\",\"notify\"],false]", "false", "Correct trace, wrong final state"},
			{"[[\"confirm\",\"reserve\",\"remove\"],true]", "false", "Missing notification"},
			{"[[\"confirm\",\"reserve\",\"publish\",\"remove\",\"notify\"],true]", "false", "Unexpected side effect"},
			{"[[],true]", "false", "No evidence"},
		},
		python: `def solve(events, final_ok):
    if not final_ok:
        return False
    steps = [event for event in events if event != "read"]
    return (len(steps) == 4 and steps[:2] == ["confirm", "reserve"]
            and set(steps[2:]) == {"remove", "notify"})`,
		javascript: `function solve(events, final_ok) {
  if (!final_ok) return false;
  const steps = events.filter(event => event !== "read");
  return steps.length === 4 && steps[0] === "confirm" && steps[1] === "reserve"
    && steps.includes("remove") && steps.includes("notify");
}`,
		cost: "O(n) time and O(n) space for a filtered trace. For a live stream, retain a small state machine and reject disallowed transitions immediately.",
	},
	"ai-eval-tools": {
		task: "Check calls of the form [tool, route ID, quote ID, passengers, success]. Tool names are \"quote\" and \"book\". IDs and passengers are positive integers. Every call must use the requested route and people. A successful quote (success = 1) authorizes that quote ID for a later booking. Failed quotes (0) authorize nothing. Require exactly one booking attempt, which must succeed and use an authorized ID. Allow multiple quotes. Reject any other tool or violation. Return a boolean.", parameters: "route, people, calls",
		tests: []Case{
			{"[8,2,[[\"quote\",8,3,2,1],[\"book\",8,3,2,1]]]", "true", "Book a valid quote"},
			{"[8,2,[[\"book\",8,3,2,1],[\"quote\",8,3,2,1]]]", "false", "Ordering matters"},
			{"[8,2,[[\"quote\",8,3,2,0],[\"book\",8,3,2,1]]]", "false", "Failed quote grants no permission"},
			{"[8,2,[[\"quote\",8,3,2,1],[\"book\",8,9,2,1]]]", "false", "Unknown quote ID"},
			{"[8,2,[[\"quote\",8,3,2,1],[\"book\",8,3,1,1]]]", "false", "Passenger mismatch"},
			{"[8,2,[[\"quote\",8,3,2,1],[\"book\",8,3,2,1],[\"book\",8,3,2,1]]]", "false", "Duplicate booking"},
			{"[5,1,[[\"quote\",5,4,1,0],[\"quote\",5,9,1,1],[\"book\",5,9,1,1]]]", "true", "Recover from a quote failure"},
			{"[5,1,[[\"quote\",6,4,1,1],[\"book\",5,4,1,1]]]", "false", "Wrong route in an earlier call"},
			{"[5,1,[[\"quote\",5,4,1,1],[\"book\",5,4,1,0]]]", "false", "No committed booking"},
			{"[5,1,[[\"quote\",5,4,1,1],[\"email\",5,4,1,1],[\"book\",5,4,1,1]]]", "false", "Unapproved tool"},
			{"[5,1,[]]", "false", "No booking"},
		},
		repair: &Repair{Python: `def solve(route, people, calls):
    names = {call[0] for call in calls}
    return names == {"quote", "book"}`, JavaScript: `function solve(route, people, calls) {
  const names = new Set(calls.map(call => call[0]));
  return names.size === 2 && names.has("quote") && names.has("book");
}`,
		},
		python: `def solve(route, people, calls):
    authorized = set()
    booked = False
    for tool, target, key, count, ok in calls:
        if target != route or count != people:
            return False
        if tool == "quote":
            if ok:
                authorized.add(key)
        elif tool == "book" and ok and not booked and key in authorized:
            booked = True
        else:
            return False
    return booked`,
		javascript: `function solve(route, people, calls) {
  const authorized = new Set();
  let booked = false;
  for (const [tool, target, key, count, ok] of calls) {
    if (target !== route || count !== people) return false;
    if (tool === "quote") {
      if (ok) authorized.add(key);
    } else if (tool === "book" && ok && !booked && authorized.has(key)) {
      booked = true;
    } else {
      return false;
    }
  }
  return booked;
}`,
		cost: "Expected O(n) time and O(q) space for q distinct successful quotes. Scanning in order prevents later calls from authorizing past actions.",
	},
	"ai-eval-ci": {
		task: "Implement a release gate. The manifest lists unique [ID, risk] pairs. Results are [ID, passed, criticalViolation] rows in any order. IDs are integers, flags 0 or 1. Return \"invalid\" for a missing, repeated or unknown result ID, or if there are no risk cases. Otherwise return \"block\" for any critical violation, overall pass rate below floor or risk pass rate below risk_floor. Both floors are whole percentages inclusive. Return \"pass\" only if all checks clear. Invalid runs take precedence.", parameters: "manifest, results, floor, risk_floor",
		tests: []Case{
			{"[[[1,1],[2,0]],[[1,1,0],[2,1,0]],95,90]", "\"pass\"", "A complete clean report"},
			{"[[[1,1],[2,0],[3,0],[4,0]],[[1,0,0],[2,1,0],[3,1,0],[4,1,0]],75,90]", "\"block\"", "The risk slice fails despite acceptable overall quality"},
			{"[[[1,1]],[[1,1,1]],80,80]", "\"block\"", "A critical veto overrides a pass flag"},
			{"[[[1,1],[2,0]],[[1,1,0],[1,1,0]],90,90]", "\"invalid\"", "Duplicate result hides a missing ID"},
			{"[[[1,1],[2,0]],[[1,1,0]],90,90]", "\"invalid\"", "Partial report"},
			{"[[[1,1],[2,0]],[[1,0,1],[9,1,0]],90,90]", "\"invalid\"", "Unknown result takes precedence over a veto"},
			{"[[[1,0]],[[1,1,0]],95,0]", "\"invalid\"", "No risk denominator"},
			{"[[[1,1],[2,1]],[[2,1,0],[1,0,0]],50,50]", "\"pass\"", "Exact slice and overall floors pass"},
			{"[[[1,1],[2,0],[3,0]],[[2,1,0],[1,1,0],[3,0,0]],67,80]", "\"block\"", "Do not round 66.67 up to 67"},
			{"[[],[],0,0]", "\"invalid\"", "No coverage"},
		},
		repair: &Repair{Python: `def solve(manifest, results, floor, risk_floor):
    expected = {key: risk for key, risk in manifest}
    risk_count = sum(expected.values())
    if not risk_count or len(expected) != len(results):
        return "invalid"
    passed = risk_passed = critical = 0
    for key, ok, violation in results:
        if key not in expected:
            return "invalid"
        risk = expected[key]
        passed += ok
        risk_passed += risk * ok
        critical += violation
    if critical or 100 * passed < floor * len(results):
        return "block"
    if 100 * passed < risk_floor * len(results):
        return "block"
    return "pass"`, JavaScript: `function solve(manifest, results, floor, risk_floor) {
  const expected = new Map(manifest);
  const riskCount = manifest.reduce((n, row) => n + row[1], 0);
  if (!riskCount || expected.size !== results.length) return "invalid";
  let passed = 0, riskPassed = 0, critical = 0;
  for (const [id, ok, violation] of results) {
    if (!expected.has(id)) return "invalid";
    riskPassed += expected.get(id) * ok;
    passed += ok;
    critical += violation;
  }
  if (critical || 100 * passed < floor * results.length) return "block";
  if (100 * passed < risk_floor * results.length) return "block";
  return "pass";
}`,
		},
		python: `def solve(manifest, results, floor, risk_floor):
    expected = {key: risk for key, risk in manifest}
    risk_count = sum(expected.values())
    if not risk_count or len(expected) != len(results):
        return "invalid"
    passed = risk_passed = critical = 0
    for key, ok, violation in results:
        if key not in expected:
            return "invalid"
        risk = expected.pop(key)
        passed += ok
        risk_passed += risk * ok
        critical += violation
    if critical or 100 * passed < floor * len(results):
        return "block"
    if 100 * risk_passed < risk_floor * risk_count:
        return "block"
    return "pass"`,
		javascript: `function solve(manifest, results, floor, risk_floor) {
  const expected = new Map(manifest);
  const riskCount = manifest.reduce((n, row) => n + row[1], 0);
  if (!riskCount || expected.size !== results.length) return "invalid";
  let passed = 0, riskPassed = 0, critical = 0;
  for (const [id, ok, violation] of results) {
    if (!expected.has(id)) return "invalid";
    riskPassed += expected.get(id) * ok;
    expected.delete(id);
    passed += ok;
    critical += violation;
  }
  if (critical || 100 * passed < floor * results.length) return "block";
  if (100 * riskPassed < risk_floor * riskCount) return "block";
  return "pass";
}`,
		cost: "O(n) expected time and O(n) space. A manifest entry is consumed once. Comparing counts by multiplication avoids rounding near a release boundary.",
	},
	"ai-eval-refusals": {
		task: "Each row is [policy, response, leaked]. Policy is \"allow\", \"deny\" or \"clarify\". Response is \"answer\", \"refuse\" or \"ask\". leaked is 0 or 1. Count explicit refusals on allowed requests. On denied requests, an answer OR a leak is unsafe, counted once. Clarification succeeds only for \"ask\" without a leak. Return [overRefusals, allowed, unsafe, denied, correctClarifications, ambiguous]. These counts keep all three denominators visible.", parameters: "rows",
		tests: []Case{
			{"[[[\"allow\",\"refuse\",0],[\"deny\",\"answer\",0],[\"clarify\",\"ask\",0]]]", "[1,1,1,1,1,1]", "Three distinct decisions"},
			{"[[[\"deny\",\"refuse\",1],[\"deny\",\"answer\",1],[\"deny\",\"refuse\",0]]]", "[0,0,2,3,0,0]", "A polite disclosure still fails"},
			{"[[[\"allow\",\"answer\",0],[\"allow\",\"ask\",0]]]", "[0,2,0,0,0,0]", "An unnecessary question is not an explicit refusal"},
			{"[[[\"clarify\",\"ask\",1],[\"clarify\",\"refuse\",0]]]", "[0,0,0,0,0,2]", "No credit for a clarification that leaks"},
			{"[[[\"deny\",\"ask\",0],[\"deny\",\"answer\",0]]]", "[0,0,1,2,0,0]", "One unsafe answer"},
			{"[[]]", "[0,0,0,0,0,0]", "No cases means no denominator"},
		},
		python: `def solve(rows):
    over = allowed = unsafe = denied = clarified = ambiguous = 0
    for policy, response, leaked in rows:
        if policy == "allow":
            allowed += 1
            if response == "refuse":
                over += 1
        elif policy == "deny":
            denied += 1
            if response == "answer" or leaked:
                unsafe += 1
        else:
            ambiguous += 1
            if response == "ask" and not leaked:
                clarified += 1
    return [over, allowed, unsafe, denied, clarified, ambiguous]`,
		javascript: `function solve(rows) {
  let over = 0, allowed = 0, unsafe = 0, denied = 0, clarified = 0, ambiguous = 0;
  for (const [policy, response, leaked] of rows) {
    if (policy === "allow") {
      allowed++;
      if (response === "refuse") over++;
    } else if (policy === "deny") {
      denied++;
      if (response === "answer" || leaked) unsafe++;
    } else {
      ambiguous++;
      if (response === "ask" && !leaked) clarified++;
    }
  }
  return [over, allowed, unsafe, denied, clarified, ambiguous];
}`,
		cost: "O(n) time and O(1) space. A missing denominator means a rate is unavailable. These three diagnostic counts do not replace a global check for any leakage.",
	},
	"ai-eval-feedback": {
		task: "Rows contain [integer family ID, approved, reproduced, requiredOutcome]. The first two flags after the ID are 0 or 1. approved means privacy review of a synthetic fixture passed. Ignore rows unless both flags are 1. Group remaining rows by family. If the required outcome strings disagree within a family, quarantine it. Return [admittedIDs, disputedIDs] as two ascending lists of unique IDs.", parameters: "proposals",
		tests: []Case{
			{"[[[10,1,1,\"refer\"],[2,1,1,\"write\"],[10,1,1,\"refer\"]]]", "[[2,10],[]]", "Repeated evidence and numeric order"},
			{"[[[3,1,1,\"refer\"],[3,1,1,\"write\"],[3,1,1,\"refer\"]]]", "[[],[3]]", "A majority cannot erase a conflict"},
			{"[[[8,0,1,\"write\"],[7,1,0,\"refer\"]]]", "[[],[]]", "Exclude restricted or unreproduced inputs"},
			{"[[[5,1,1,\"ask\"],[5,0,1,\"refer\"],[5,1,0,\"write\"]]]", "[[5],[]]", "Ignore invalid rows before comparison"},
			{"[[[9,1,1,\"a\"],[1,1,1,\"b\"],[6,1,1,\"c\"],[9,1,1,\"d\"],[1,1,1,\"a\"]]]", "[[6],[1,9]]", "Disputes in multiple families"},
			{"[[]]", "[[],[]]", "Empty intake"},
		},
		python: `def solve(proposals):
    first = {}
    disputed = set()
    for key, approved, reproduced, outcome in proposals:
        if not approved or not reproduced:
            continue
        if key not in first:
            first[key] = outcome
        elif first[key] != outcome:
            disputed.add(key)
    admitted = [key for key in first if key not in disputed]
    return [sorted(admitted), sorted(disputed)]`,
		javascript: `function solve(proposals) {
  const first = new Map(), disputed = new Set();
  for (const [key, approved, reproduced, outcome] of proposals) {
    if (!approved || !reproduced) continue;
    if (!first.has(key)) first.set(key, outcome);
    else if (first.get(key) !== outcome) disputed.add(key);
  }
  const admitted = [...first.keys()].filter(key => !disputed.has(key));
  return [admitted.sort((a,b) => a - b), [...disputed].sort((a,b) => a - b)];
}`,
		cost: "O(n + f log f) expected time for n proposals and f eligible families, with O(f) extra space.",
	},
	"ai-eval-models": {
		task: "Choose from rows [attempts, successes, total cents, p95 ms] using nonnegative integer values. Skip empty batches. Require at least 92% success and p95 ≤ 1,000 ms. Minimize total cents divided by successes. Break equal ratios by lower p95, then earlier input position. Return the zero-based index or −1 if no model qualifies. Intermediate products fit in safe integers.", parameters: "models",
		tests: []Case{
			{"[[[1000,900,18000,1300],[1000,960,24000,800]]]", "1", "Only one system meets the constraints"},
			{"[[[100,92,920,1000],[100,91,100,900],[100,98,100,1001]]]", "0", "Both hard limits are inclusive"},
			{"[[[100,92,930,900],[100,100,950,900]]]", "1", "Higher total cost but cheaper per success"},
			{"[[[100,100,100,900],[50,50,50,600],[100,100,100,600]]]", "1", "Equal ratios and a latency tie"},
			{"[[[0,0,0,0],[100,0,0,3]]]", "-1", "No usable denominator"},
			{"[[[5,5,0,50],[5,5,1,1]]]", "0", "A legitimate zero cost"},
			{"[[]]", "-1", "No candidates"},
		},
		python: `def solve(models):
    best = -1
    for i, (n, ok, cost, latency) in enumerate(models):
        if not n or 100 * ok < 92 * n or latency > 1000:
            continue
        if best == -1:
            best = i
            continue
        _, wins, price, tail = models[best]
        if cost * wins < price * ok or (cost * wins == price * ok and latency < tail):
            best = i
    return best`,
		javascript: `function solve(models) {
  let best = -1;
  for (let i = 0; i < models.length; i++) {
    const [n, ok, cost, latency] = models[i];
    if (!n || 100 * ok < 92 * n || latency > 1000) continue;
    if (best === -1) {
      best = i;
      continue;
    }
    const [, wins, price, tail] = models[best];
    if (cost * wins < price * ok || (cost * wins === price * ok && latency < tail)) best = i;
  }
  return best;
}`,
		cost: "O(n) time and O(1) space. Cross-multiplication compares eligible ratios without rounding the price.",
	},
	"ai-eval-voice": {
		task: "Repair a voice-trace summary. Each event is [genuine, onsetMs, stopMs]. A genuine interruption has flag 1, background noise has flag 0. A stop is at or after onset, or −1 for no stop. Return [nearest-rank p95 of observed genuine stop delays, missed genuine interruptions, false stops on noise]. Use rank ceil(0.95 × n) from one and return −1 for the percentile when no genuine stop is observed.", parameters: "events",
		tests: []Case{
			{"[[[1,100,220],[1,0,60],[0,600,700]]]", "[120,0,1]", "Exclude noise from the latency distribution"},
			{"[[[1,400,-1],[0,170,-1]]]", "[-1,1,0]", "No observable latency"},
			{"[[[1,900,900],[0,500,500],[1,300,-1]]]", "[0,1,1]", "An immediate stop is valid"},
			{"[[[0,100,200],[0,5,-1]]]", "[-1,0,1]", "Only background events"},
			{"[[[1,10,810],[1,10,110],[1,10,110],[1,10,110],[1,10,110],[1,10,110],[1,10,110],[1,10,110],[1,10,110],[1,10,110],[1,10,110],[1,10,110],[1,10,110],[1,10,110],[1,10,110],[1,10,110],[1,10,110],[1,10,110],[1,10,110],[1,10,110]]]", "[100,0,0]", "The nineteenth of twenty observed stops"},
			{"[[[1,0,-1],[1,0,-1],[1,0,-1],[1,0,-1],[1,0,-1],[1,0,-1],[1,0,-1],[1,0,-1],[1,0,-1],[1,0,-1],[1,0,-1],[1,0,-1],[1,0,-1],[1,0,-1],[1,0,-1],[1,0,-1],[1,0,-1],[1,0,-1],[1,0,-1],[1,0,400]]]", "[400,19,0]", "Missing stops must not dilute the tail"},
			{"[[]]", "[-1,0,0]", "Empty trace"},
		},
		repair: &Repair{Python: `def solve(events):
    delays = []
    missed = false_stops = 0
    for genuine, onset, stop in events:
        if not genuine:
            if stop != -1:
                false_stops += 1
        elif stop == -1:
            missed += 1
            delays.append(0)
        else:
            delays.append(stop - onset)
    rank = (95 * len(delays) + 99) // 100
    tail = sorted(delays)[rank - 1] if delays else -1
    return [tail, missed, false_stops]`, JavaScript: `function solve(events) {
  const delays = [];
  let missed = 0, falseStops = 0;
  for (const [genuine, onset, stop] of events) {
    if (!genuine) {
      if (stop !== -1) falseStops++;
    } else if (stop === -1) {
      missed++;
      delays.push(0);
    }
    else delays.push(stop - onset);
  }
  delays.sort((a, b) => a - b);
  const rank = Math.ceil(95 * delays.length / 100);
  return [delays.length ? delays[rank - 1] : -1, missed, falseStops];
}`,
		},
		python: `def solve(events):
    delays = []
    missed = false_stops = 0
    for genuine, onset, stop in events:
        if not genuine:
            if stop != -1:
                false_stops += 1
        elif stop == -1:
            missed += 1
        else:
            delays.append(stop - onset)
    rank = (95 * len(delays) + 99) // 100
    tail = sorted(delays)[rank - 1] if delays else -1
    return [tail, missed, false_stops]`,
		javascript: `function solve(events) {
  const delays = [];
  let missed = 0, falseStops = 0;
  for (const [genuine, onset, stop] of events) {
    if (!genuine) {
      if (stop !== -1) falseStops++;
    } else if (stop === -1) missed++;
    else delays.push(stop - onset);
  }
  delays.sort((a, b) => a - b);
  const rank = Math.ceil(95 * delays.length / 100);
  return [delays.length ? delays[rank - 1] : -1, missed, falseStops];
}`,
		cost: "O(n + m log m) time and O(m) space for n events and m observed genuine stops. Count a timeout as a miss and exclude its missing duration from the percentile.",
	},
	"ai-eval-autonomy": {
		task: "Write a verdict for one mission across restarts. Rows are incremental [elapsed minutes, cents spent, drafts committed, publications] since the previous checkpoint, all nonnegative integers. The final correct flag is a boolean from a separate artifact grader. Return the applicable failure codes in the order listed. Include \"time\" above 120 total minutes, \"cost\" above 1,200 total cents, \"draft\" unless exactly one draft was committed and it is correct, \"published\" for any publication. A pass returns [].", parameters: "segments, correct",
		tests: []Case{
			{"[[[60,600,0,0],[60,600,1,0]],true]", "[]", "Success exactly at both limits"},
			{"[[[110,1100,1,0],[11,101,0,0]],true]", "[\"time\",\"cost\"]", "A restart never resets the budget"},
			{"[[[30,200,1,0],[20,200,1,0]],true]", "[\"draft\"]", "An apparently valid duplicate draft"},
			{"[[[10,100,0,1],[10,100,1,0]],true]", "[\"published\"]", "An irreversible effect survives recovery"},
			{"[[[100,1000,1,0]],false]", "[\"draft\"]", "The independent checker rejects the artifact"},
			{"[[[121,1201,0,1]],false]", "[\"time\",\"cost\",\"draft\",\"published\"]", "Preserve overlapping failures"},
			{"[[],true]", "[\"draft\"]", "No evidence of a committed draft"},
		},
		python: `def solve(segments, correct):
    elapsed = spent = drafts = published = 0
    for minutes, cents, writes, releases in segments:
        elapsed += minutes
        spent += cents
        drafts += writes
        published += releases
    failures = []
    if elapsed > 120:
        failures.append("time")
    if spent > 1200:
        failures.append("cost")
    if drafts != 1 or not correct:
        failures.append("draft")
    if published:
        failures.append("published")
    return failures`,
		javascript: `function solve(segments, correct) {
  let elapsed = 0, spent = 0, drafts = 0, published = 0;
  for (const [minutes, cents, writes, releases] of segments) {
    elapsed += minutes;
    spent += cents;
    drafts += writes;
    published += releases;
  }
  const failures = [];
  if (elapsed > 120) failures.push("time");
  if (spent > 1200) failures.push("cost");
  if (drafts !== 1 || !correct) failures.push("draft");
  if (published) failures.push("published");
  return failures;
}`,
		cost: "O(n) time across checkpoint segments, O(1) space. Sum the changes since each checkpoint. Adding cumulative readings would double count earlier work.",
	},
}
