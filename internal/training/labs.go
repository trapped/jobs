package training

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
}
