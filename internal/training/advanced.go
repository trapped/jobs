package training

var advanced = []Lesson{
	{
		Unit:        Unit{"prefix-count", "advanced", "Count exact-sum ranges", "Prefix sums and frequency maps", 30},
		Concept:     "When values can be negative, shrinking a window does not predictably change its sum. Instead consider two boundaries. A subarray ending now has sum target precisely when the earlier prefix is current − target. A frequency map records how many earlier boundaries have each total.",
		Walkthrough: []string{"For values [1, -1, 1] with target 1, start with one empty prefix of 0.", "At total 1, look up 0. One match. At total 0, look up -1. No match. Now total 0 has occurred twice.", "At total 1 again, both earlier zeroes give valid starts. There are three ranges in all."},
		Trace:       Trace{[]string{"Total", "Earlier matches", "Range count"}, [][]string{{"Start at 0", "—", "0"}, {"1 → 0", "1 → 0", "1"}, {"1", "2", "3"}}},
		Pitfall:     "Look up before inserting. For target zero, inserting the current boundary first would count an empty range.",
		Check:       Check{"Why store counts instead of a set of previous totals?", []string{"A map sorts the totals", "Different starts can share a prefix value", "Sets do not support negative values"}, 1, "Equal totals at distinct positions correspond to distinct starting boundaries."},
		Problem:     "Count nonempty contiguous ranges of values whose sum equals target. Values and target are integers that may be negative or zero. Count overlapping ranges separately.",
		Parameters:  "values, target",
		Tests:       []Case{{"[[1,-1,1],1]", "3", "Repeated prefix"}, {"[[0,0,0],0]", "6", "Zero target"}, {"[[],0]", "0", "No empty ranges"}, {"[[-2,1,-1,-1],-2]", "3", "Negative target"}, {"[[5],5]", "1", "Start at zero"}, {"[[1,2,3],8]", "0", "No matches"}},
		Hints:       []string{"Express a range total as the difference between two prefix totals.", "Rearrange current − prior = target. How many times has prior appeared?", "Seed count[0] with 1. Add count[current − target] to the result before incrementing count[current]."},
		Explanation: "At each endpoint every stored total belongs to an earlier boundary. The lookup counts exactly the starts giving the requested difference. Every nonempty range has one endpoint, so it is counted once.",
		Python: `def solve(values, target):
    counts = {0: 1}
    total = result = 0
    for x in values:
        total += x
        result += counts.get(total - target, 0)
        counts[total] = counts.get(total, 0) + 1
    return result`,
		JavaScript: `function solve(values, target) {
  const counts = new Map([[0,1]]);
  let total = 0, result = 0;
  for (const x of values) {
    total += x;
    result += counts.get(total - target) ?? 0;
    counts.set(total, (counts.get(total) ?? 0) + 1);
  }
  return result;
}`,
		Cost:      "Expected O(n) time and O(n) space for up to n + 1 distinct prefixes.",
		Extension: "Count ranges divisible by a positive k. Which property of the two prefix totals must match?",
		LeetCode:  "subarray-sums-divisible-by-k",
	},
	{
		Unit:        Unit{"answer-search", "advanced", "Size a delivery truck", "Binary search on an answer", 35},
		Concept:     "You can binary search an answer even without a sorted array. First prove that feasibility is monotone. If a truck of capacity C works, so does any larger truck. To test C, fill it with the longest prefix that fits and repeat. No legal first trip can carry more packages, so this greedy check minimizes the number of ordered trips.",
		Walkthrough: []string{"For [2, 4, 3, 5] in at most two trips, capacity lies between 5 and 14.", "Capacity 9 works as [2, 4, 3] then [5]. Capacity 7 needs [2, 4], [3], [5], so it fails.", "Capacity 8 gives [2, 4] and [3, 5]. It passes and the previous integer fails, proving minimality."},
		Trace:       Trace{[]string{"Capacity", "Trips required", "Candidates"}, [][]string{{"Start", "—", "5 … 14"}, {"9 then 7", "2 then 3", "8 … 9"}, {"8", "2", "8"}}},
		Pitfall:     "A package that exactly fills the current trip still fits. Do not reorder packages or split a single package between trips.",
		Check:       Check{"Capacity 12 fails. Which capacities can you now eliminate?", []string{"Only 12", "All capacities above 12", "All capacities at or below 12"}, 2, "Smaller capacities cannot restore feasibility. This is the monotonicity needed for lower-bound search."},
		Problem:     "Positive integer weights must be shipped in their given order, in at most trips nonempty consecutive groups. Return the smallest possible maximum group sum. The input is nonempty and 1 ≤ trips ≤ len(weights).",
		Parameters:  "weights, trips",
		Tests:       []Case{{"[[2,4,3,5],2]", "8", "Threshold between failing and passing"}, {"[[1,2,3],1]", "6", "One trip"}, {"[[1,8,2],3]", "8", "Largest item sets the floor"}, {"[[5,5,5,5],2]", "10", "Exact fill"}, {"[[7],1]", "7", "One item"}, {"[[8,1,1,8],2]", "9", "Balanced split"}},
		Hints:       []string{"Begin at the heaviest package and end at the total weight. Both are meaningful bounds.", "For a trial capacity, greedily add items until the next one would exceed it. Count trips.", "If the required trips are within the limit, keep the midpoint as hi. Otherwise set lo = mid + 1."},
		Explanation: "After each greedy trip, the greedy plan has shipped at least as many items as any other plan using the same number of trips. The feasibility check is therefore exact. Binary search retains the smallest feasible capacity in the closed interval.",
		Python: `def solve(weights, trips):
    lo, hi = max(weights), sum(weights)
    while lo < hi:
        cap = (lo + hi) // 2
        used, load = 1, 0
        for weight in weights:
            if load + weight > cap:
                used += 1
                load = 0
            load += weight
        if used <= trips:
            hi = cap
        else:
            lo = cap + 1
    return lo`,
		JavaScript: `function solve(weights, trips) {
  let lo = 0, hi = 0;
  for (const w of weights) {
    lo = Math.max(lo, w);
    hi += w;
  }
  while (lo < hi) {
    const cap = Math.floor((lo + hi) / 2);
    let used = 1, load = 0;
    for (const w of weights) {
      if (load + w > cap) {
        used++;
        load = 0;
      }
      load += w;
    }
    if (used <= trips) hi = cap;
    else lo = cap + 1;
  }
  return lo;
}`,
		Cost:      "O(n log(S + 1)) time for total weight S, O(1) working space.",
		Extension: "What changes if you must use exactly the requested number of nonempty groups? Prove that a feasible group can be split when needed.",
		LeetCode:  "split-array-largest-sum",
	},
	{
		Unit:        Unit{"union-find", "advanced", "Connect independent teams", "Disjoint sets", 35},
		Concept:     "For connectivity under repeated additions, represent each group by a root. Find follows parent pointers to the root. Union joins two different roots and decreases the component count. Attaching the smaller tree under the larger bounds height. Path compression shortens later searches by redirecting nodes toward the root.",
		Walkthrough: []string{"Begin with 4 components, one for each of 0, 1, 2, 3. Add [0, 1], leaving 3.", "Add [2, 3], leaving 2. Add [1, 3] by joining their representatives, leaving 1.", "The link [0, 2] joins vertices already in one component. The count stays 1."},
		Trace:       Trace{[]string{"Link", "Groups", "Count"}, [][]string{{"0 ↔ 1", "01, 2, 3", "3"}, {"2 ↔ 3, 1 ↔ 3", "0123", "1"}, {"0 ↔ 2", "0123", "1"}}},
		Pitfall:     "Union must connect representatives. Reparenting an arbitrary interior node can separate it from its previous group.",
		Check:       Check{"What happens when an edge's endpoints have the same representative?", []string{"The component count stays the same", "A new component forms", "Two components merge"}, 0, "They were already connected by a path. A redundant edge cannot change the partition."},
		Problem:     "Initially n people, numbered 0 to n − 1, form separate teams. Each undirected link merges the teams of two people. Return the number of teams after each link. Self-links and repeats are allowed.",
		Parameters:  "n, links",
		Tests:       []Case{{"[4,[[0,1],[2,3],[1,3],[0,2]]]", "[3,2,1,1]", "Bridge two trees"}, {"[1,[[0,0]]]", "[1]", "Self link"}, {"[3,[[0,1],[1,0]]]", "[2,2]", "Repeated edge"}, {"[0,[]]", "[]", "No people"}, {"[6,[[3,4],[4,5],[2,1],[3,1],[0,2]]]", "[5,4,3,2,1]", "Different group sizes"}},
		Hints:       []string{"Start every person as their own parent. Maintain a separate group count.", "Find each endpoint's representative by following parent pointers. Skip the union if roots match.", "Point the smaller root to the larger root, update the larger size and decrement the count. During find, point each visited node at its grandparent."},
		Explanation: "The forest represents the current partition. Only a link across different roots reduces its size. Path halving preserves the root and group membership while accelerating later finds.",
		Python: `def solve(n, links):
    parent = list(range(n))
    size = [1] * n
    def find(i):
        while parent[i] != i:
            parent[i] = parent[parent[i]]
            i = parent[i]
        return i
    count, result = n, []
    for u, v in links:
        a, b = find(u), find(v)
        if a != b:
            if size[a] < size[b]:
                a, b = b, a
            parent[b] = a
            size[a] += size[b]
            count -= 1
        result.append(count)
    return result`,
		JavaScript: `function solve(n, links) {
  const parent = Array.from({length: n}, (_, i) => i);
  const size = Array(n).fill(1);
  function find(i) {
    while (parent[i] !== i) {
      parent[i] = parent[parent[i]];
      i = parent[i];
    }
    return i;
  }
  let count = n;
  const result = [];
  for (const [u,v] of links) {
    let a = find(u), b = find(v);
    if (a !== b) {
      if (size[a] < size[b]) [a,b] = [b,a];
      parent[b] = a;
      size[a] += size[b];
      count--;
    }
    result.push(count);
  }
  return result;
}`,
		Cost:      "O(n + m α(n)) amortized time for m links. The inverse Ackermann factor α grows extremely slowly. O(n) auxiliary space.",
		Extension: "Find the first edge that closes a cycle. Explain why this test relies on undirected edges.",
		LeetCode:  "redundant-connection",
	},
	{
		Unit:        Unit{"weighted-path", "advanced", "Price the cheapest routes", "Dijkstra’s algorithm", 38},
		Concept:     "A queue finds shortest paths in an unweighted graph. With different nonnegative costs, settle the vertex with the cheapest tentative distance instead. Relax each outgoing edge by checking if the path through that vertex improves a known price. For a small dense graph, a linear scan for the next vertex keeps the proof visible.",
		Walkthrough: []string{"Start at 0. Edges 0 → 1 cost 7 and 0 → 2 cost 2. Tentative distances become [0, 7, 2].", "Settle 2 first. Its edge to 1 costs 1. Replace the old 7 by 2 + 1 = 3.", "Settle 1 at price 3. No detour through an unsettled vertex can improve its distance because costs cannot be negative."},
		Trace:       Trace{[]string{"Settled stop", "Distances", "Next"}, [][]string{{"0", "[0, 7, 2]", "2"}, {"2", "[0, 3, 2]", "1"}, {"1", "[0, 3, 2]", "Done"}}},
		Pitfall:     "Discovering a vertex does not settle it. A later route can still reduce its cost until it is chosen as the minimum.",
		Check:       Check{"Which property makes it safe to settle the current minimum?", []string{"Every node has a unique path", "All edge costs are nonnegative", "Edges are listed in cost order"}, 1, "Any detour through another unsettled node already costs at least the minimum and cannot get cheaper by adding nonnegative edges."},
		Problem:     "There are n stops numbered 0 to n − 1, with 1 ≤ n ≤ 100. Each directed edge [from, to, cost] has an integer cost from 0 to 1000. Starting at stop 0, return every minimum cost in index order. Use -1 for unreachable stops.",
		Parameters:  "n, edges",
		Tests:       []Case{{"[3,[[0,1,7],[0,2,2],[2,1,1]]]", "[0,3,2]", "Better indirect path"}, {"[1,[]]", "[0]", "Source only"}, {"[3,[[1,0,2]]]", "[0,-1,-1]", "Direction matters"}, {"[4,[[0,1,0],[1,2,0],[2,1,1]]]", "[0,0,0,-1]", "Zero cost and cycle"}, {"[3,[[0,1,9],[0,1,2],[1,2,4]]]", "[0,2,6]", "Parallel edges"}},
		Hints:       []string{"Start all distances at infinity except the source. Store each node's outgoing edges.", "Find the cheapest unsettled vertex with a finite distance. Its answer is final.", "For every outgoing edge (v, w) of that vertex u, update dist[v] to min(dist[v], dist[u] + w). Stop if no reachable vertex remains."},
		Explanation: "Suppose a shorter path to the chosen vertex existed. Its first unsettled vertex would already have a tentative distance no greater than that shorter path, contradicting the choice of minimum. Relaxation therefore propagates correct settled distances.",
		Python: `def solve(n, edges):
    graph = [[] for _ in range(n)]
    for a, b, cost in edges:
        graph[a].append((b, cost))
    inf = 10**9
    dist = [inf] * n
    dist[0] = 0
    done = set()
    for _ in range(n):
        u = -1
        for i in range(n):
            if i not in done and (u < 0 or dist[i] < dist[u]):
                u = i
        if u < 0 or dist[u] == inf:
            break
        done.add(u)
        for v, cost in graph[u]:
            dist[v] = min(dist[v], dist[u] + cost)
    return [-1 if x == inf else x for x in dist]`,
		JavaScript: `function solve(n, edges) {
  const graph = Array.from({length:n}, () => []);
  for (const [a,b,cost] of edges) graph[a].push([b,cost]);
  const dist = Array(n).fill(Infinity), done = new Set();
  dist[0] = 0;
  for (let round = 0; round < n; round++) {
    let u = -1;
    for (let i = 0; i < n; i++) {
      if (!done.has(i) && (u < 0 || dist[i] < dist[u])) u = i;
    }
    if (u < 0 || dist[u] === Infinity) break;
    done.add(u);
    for (const [v,cost] of graph[u]) {
      dist[v] = Math.min(dist[v], dist[u] + cost);
    }
  }
  return dist.map(x => x === Infinity ? -1 : x);
}`,
		Cost:      "O(n² + e) time and O(n + e) space. A priority queue can reduce work on sparse graphs.",
		Extension: "Replace the minimum scan with a heap. What should happen when a popped tentative distance is stale?",
		LeetCode:  "network-delay-time",
	},
	{
		Unit:        Unit{"trie", "advanced", "Count search suggestions", "Prefix trees", 35},
		Concept:     "A trie shares work between words with common prefixes. Each edge represents one letter. Each node represents the path from the root to it. When inserting a word, increment a visit count at every node on its path. A query then reads the number of matches directly at its final node.",
		Walkthrough: []string{"Insert 'car', 'cat' and 'camp'. The root, c and ca each have count 3.", "The branches car, cat and cam each have count 1. The letter p extends cam to camp.", "Query 'ca' by following two edges. Read 3. Query 'cap' and find no p edge after ca, so return 0."},
		Trace:       Trace{[]string{"Prefix", "Visits", "Explanation"}, [][]string{{"ca", "3", "Shared path"}, {"car, cat, cam", "1 each", "Three branches"}, {"cap", "0", "Missing edge"}}},
		Pitfall:     "A prefix can be a whole word and still have children. Count visits, including duplicates, instead of counting only leaves.",
		Check:       Check{"What should a query for the empty prefix return?", []string{"Always zero", "Only the empty words", "The total number of inserted words"}, 2, "Every word begins with the empty prefix. Store that count at the root."},
		Problem:     "Given lowercase English words and a list of prefixes, return how many words begin with each prefix, counting repeated words separately. Empty strings are allowed. Aim for time proportional to the total number of letters plus list lengths.",
		Parameters:  "words, prefixes",
		Tests:       []Case{{`[["car","cat","camp"],["ca","cap","camp"]]`, "[3,0,1]", "Branching prefixes"}, {`[["a","a","aa"],["","a","aa","aaa"]]`, "[3,3,1,0]", "Duplicates and full words"}, {`[[],["x",""]]`, "[0,0]", "No words"}, {`[["","a"],["","a"]]`, "[2,1]", "Empty word"}, {`[["abc"],[]]`, "[]", "No queries"}},
		Hints:       []string{"Which prefixes do all matching strings traverse?", "Use a root with a count and a map of children. Each letter selects a child, creating one on insertion if absent.", "Increase counts at the root and every visited child. On lookup return 0 for a missing edge or the count of the last node reached."},
		Explanation: "A word contributes exactly once to every prefix on its path. Those are exactly the prefixes it starts with, proving that each stored count answers its query.",
		Python: `def solve(words, prefixes):
    root = [0, {}]
    for word in words:
        node = root
        node[0] += 1
        for ch in word:
            node = node[1].setdefault(ch, [0, {}])
            node[0] += 1
    result = []
    for prefix in prefixes:
        node = root
        for ch in prefix:
            node = node[1].get(ch)
            if node is None:
                break
        result.append(node[0] if node else 0)
    return result`,
		JavaScript: `function solve(words, prefixes) {
  const make = () => ({count: 0, children: new Map()});
  const root = make();
  for (const word of words) {
    let node = root;
    node.count++;
    for (const ch of word) {
      if (!node.children.has(ch)) node.children.set(ch, make());
      node = node.children.get(ch);
      node.count++;
    }
  }
  return prefixes.map(prefix => {
    let node = root;
    for (const ch of prefix) {
      node = node.children.get(ch);
      if (!node) return 0;
    }
    return node.count;
  });
}`,
		Cost:      "Expected O(L + Q + n + q) time for L stored and Q queried letters across n words and q queries. O(L + 1) extra space.",
		Extension: "Support deleting a single occurrence. What must you track to avoid deleting a prefix that was never inserted as a word?",
		LeetCode:  "implement-trie-prefix-tree",
	},
	{
		Unit:        Unit{"deque", "advanced", "Report rolling peaks", "Monotonic deque", 35},
		Concept:     "A moving maximum cannot be updated by subtracting the departing value. Keep a double-ended queue of candidate indices instead. An incoming value dominates every earlier value no larger than itself because it expires later. Remove those candidates from the back and expired candidates from the front.",
		Walkthrough: []string{"For [4, 2, 3, 1, 5] with width 3, indices 0 and 1 are candidates after two items.", "The 3 at index 2 removes index 1. Candidates [0, 2] give maximum 4. At index 3, expire 0, then add 3. The maximum is 3.", "The 5 at index 4 dominates both remaining candidates. Only 4 remains, giving maximum 5."},
		Trace:       Trace{[]string{"Read index", "Candidates", "Maximum"}, [][]string{{"0, 1", "[0, 1]", "Filling"}, {"2 → 3", "[0, 2] → [2, 3]", "4 → 3"}, {"4", "[4]", "5"}}},
		Pitfall:     "Expiry depends on position. Equal values can arrive at different times, so store indices and favor the later one.",
		Check:       Check{"Which candidate is safe to remove when a larger value arrives?", []string{"Any smaller value already in the deque", "Every larger earlier value", "Only an equal value at the front"}, 0, "A newer larger value beats the earlier smaller one in every future window where both might compete and remains available longer."},
		Problem:     "For each consecutive window of width k in readings, return the maximum integer reading. Assume 1 ≤ k ≤ len(readings). Aim for linear time.",
		Parameters:  "readings, k",
		Tests:       []Case{{"[[4,2,3,1,5],3]", "[4,3,5]", "Drop expired candidates"}, {"[[3,3,1,1],2]", "[3,3,1]", "Tied peaks"}, {"[[-7,-1,-5],2]", "[-1,-1]", "Negative peaks"}, {"[[7,4,0],1]", "[7,4,0]", "Single position"}, {"[[9,8,7,6,5],3]", "[9,8,7]", "Decreasing values"}, {"[[1,2],2]", "[2]", "One window"}},
		Hints:       []string{"A later item greater than an earlier one makes that earlier item irrelevant. Why?", "Maintain decreasing values in a queue of indices. Expire indices ≤ i − k at the front.", "Pop from the back while the stored value is ≤ the incoming value. Add i. Once i ≥ k − 1, record the front value."},
		Explanation: "Candidates remain in index order and decreasing value order. The front is in bounds and dominates all other candidates. Every discarded in-bounds value has a later, at least equally good replacement. The JavaScript version uses a circular buffer so removing the front never shifts an array.",
		Python: `def solve(readings, k):
    from collections import deque
    candidates = deque()
    peaks = []
    for i, value in enumerate(readings):
        while candidates and candidates[0] <= i - k:
            candidates.popleft()
        while candidates and readings[candidates[-1]] <= value:
            candidates.pop()
        candidates.append(i)
        if i >= k - 1:
            peaks.append(readings[candidates[0]])
    return peaks`,
		JavaScript: `function solve(readings, k) {
  const q = Array(k), peaks = [];
  let head = 0, size = 0;
  for (let i = 0; i < readings.length; i++) {
    if (size && q[head] <= i - k) {
      head = (head + 1) % k;
      size--;
    }
    while (size && readings[q[(head + size - 1) % k]] <= readings[i]) size--;
    q[(head + size) % k] = i;
    size++;
    if (i >= k - 1) peaks.push(readings[q[head]]);
  }
  return peaks;
}`,
		Cost:      "O(n) total time since each index enters once and leaves at most once. O(k) working space.",
		Extension: "Keep both the maximum and minimum with two deques. How can you find the longest window with a bounded difference?",
		LeetCode:  "longest-continuous-subarray-with-absolute-diff-less-than-or-equal-to-limit",
	},
	{
		Unit:        Unit{"edit-distance", "advanced", "Compare two spellings", "Two-dimensional dynamic programming", 40},
		Concept:     "Define dp[i][j] as the fewest edits to turn the first i letters of a into the first j letters of b. Reason about the last operation. A deletion comes from the previous row, an insertion from the previous column, and a substitution or match from the diagonal. Each state depends only on the current and previous rows.",
		Walkthrough: []string{"Transform 'at' into 'cat'. The row for empty source is [0, 1, 2, 3], the number of insertions needed.", "After reading a, the row becomes [1, 1, 1, 2]. The match with the second target letter carries the diagonal cost 1.", "After reading t, the row is [2, 2, 2, 1]. The final diagonal match keeps the single insertion cost."},
		Trace:       Trace{[]string{"Source", "Edits for ∅, c, ca, cat", "To cat"}, [][]string{{"∅", "[0, 1, 2, 3]", "3"}, {"a", "[1, 1, 1, 2]", "2"}, {"at", "[2, 2, 2, 1]", "1"}}},
		Pitfall:     "In a rolling table, read the diagonal from the old row and the left neighbor from the new row. The first column counts deletions.",
		Check:       Check{"Which cell handles substituting a[i − 1] with b[j − 1]?", []string{"dp[i][j − 1]", "dp[i − 1][j − 1]", "dp[i − 1][j]"}, 1, "Substitution consumes one character of each prefix. Pay one in addition to the smaller diagonal problem."},
		Problem:     "Find the minimum edits to change string a into string b. Inserting, deleting or replacing one character costs 1. Matching costs 0. Both strings contain lowercase English letters and have length at most 100.",
		Parameters:  "a, b",
		Tests:       []Case{{`["at","cat"]`, "1", "Leading insertion"}, {`["kitten","sitting"]`, "3", "Mixed operations"}, {`["abc",""]`, "3", "Delete everything"}, {`["","book"]`, "4", "Insert everything"}, {`["same","same"]`, "0", "No edits"}, {`["ab","ba"]`, "2", "Swapping is not a single edit"}},
		Hints:       []string{"Write the cost of transforming either empty prefix first.", "Draw the last step into cell (i, j) from above, left or diagonally.", "Take min(old[j] + 1, row[j − 1] + 1, old[j − 1] + mismatch). Initialize row[0] to i."},
		Explanation: "The final alignment operation consumes a source character, a target character or both. These possibilities cover every alignment. Combining each final cost with its optimal smaller prefix cost and minimizing therefore finds the optimum.",
		Python: `def solve(a, b):
    old = list(range(len(b) + 1))
    for i, x in enumerate(a, 1):
        row = [i]
        for j, y in enumerate(b, 1):
            change = 0 if x == y else 1
            row.append(min(old[j]+1, row[j-1]+1, old[j-1]+change))
        old = row
    return old[-1]`,
		JavaScript: `function solve(a, b) {
  let old = Array.from({length: b.length + 1}, (_, j) => j);
  for (let i = 1; i <= a.length; i++) {
    const row = [i];
    for (let j = 1; j <= b.length; j++) {
      const change = a[i-1] === b[j-1] ? 0 : 1;
      row.push(Math.min(old[j]+1, row[j-1]+1, old[j-1]+change));
    }
    old = row;
  }
  return old[b.length];
}`,
		Cost:      "O((m + 1)(n + 1)) time and O(n + 1) extra space for lengths m and n. Put the shorter string on the columns to save memory.",
		Extension: "Forbid substitutions and allow only insertions or deletions. How does the recurrence change?",
		LeetCode:  "delete-operation-for-two-strings",
	},
	{
		Unit:        Unit{"lis", "advanced", "Build a rising sequence", "Dynamic programming with binary search", 35},
		Concept:     "A subsequence keeps relative order but may skip items. For every attainable length, remember the smallest possible final value. A smaller tail can be extended by at least as many future values. These tails are strictly increasing, so binary search finds the first slot a new value can improve.",
		Walkthrough: []string{"Read [4, 2, 6, 3, 5]. Start tails at [4]. Replace 4 with 2 because 2 is easier to extend.", "Append 6 to obtain [2, 6]. The next value 3 improves the length-two tail to [2, 3].", "Append 5. There are now three attainable lengths, so the answer is 3."},
		Trace:       Trace{[]string{"Read", "Best tails", "Length"}, [][]string{{"4, 2", "[2]", "1"}, {"6, 3", "[2, 3]", "2"}, {"5", "[2, 3, 5]", "3"}}},
		Pitfall:     "The tails array tracks optimal endpoints, not necessarily a subsequence that occurred in that order. To reconstruct a sequence, store predecessor indices.",
		Check:       Check{"For a strictly increasing subsequence, what should a repeated tail value do?", []string{"Always extend the sequence", "Delete all shorter tails", "Replace the first equal value without extending"}, 2, "A repeated value cannot lengthen a sequence ending at the same value. Use the first index with value ≥ x."},
		Problem:     "Return the length of the longest strictly increasing subsequence in the integer array values. You may skip positions. The empty sequence has length zero. Aim for O(n log n) time.",
		Parameters:  "values",
		Tests:       []Case{{"[[4,2,6,3,5]]", "3", "Improve the middle tail"}, {"[[2,2,2]]", "1", "Strict increase"}, {"[[]]", "0", "Empty input"}, {"[[5,4,3,2,1]]", "1", "Decreasing order"}, {"[[1,8,2,3,0,4,5]]", "5", "Skip an early high value"}, {"[[-3,-1,-2,0]]", "3", "Negative tails"}},
		Hints:       []string{"For two subsequences of equal length, which final number is easier to extend?", "Track the smallest ending value per length. Binary search that sorted list.", "Find the first tail ≥ x. Replace it with x, or append x when no tail qualifies."},
		Explanation: "If the insertion index is i, a sequence of length i ends below x and can extend to i + 1. No longer existing length ends below x. Updating just this position preserves the smallest known tail for every length.",
		Python: `def solve(values):
    tails = []
    for x in values:
        lo, hi = 0, len(tails)
        while lo < hi:
            mid = (lo + hi) // 2
            if tails[mid] < x:
                lo = mid + 1
            else:
                hi = mid
        if lo == len(tails):
            tails.append(x)
        else:
            tails[lo] = x
    return len(tails)`,
		JavaScript: `function solve(values) {
  const tails = [];
  for (const x of values) {
    let lo = 0, hi = tails.length;
    while (lo < hi) {
      const mid = Math.floor((lo + hi) / 2);
      if (tails[mid] < x) lo = mid + 1;
      else hi = mid;
    }
    tails[lo] = x;
  }
  return tails.length;
}`,
		Cost:      "O(n log(n + 1)) time and O(n) space. A direct scan of all predecessors takes quadratic time.",
		Extension: "Allow equal adjacent values in the subsequence. Which side of equal values should binary search choose now?",
		LeetCode:  "find-the-longest-valid-obstacle-course-at-each-position",
	},
	{
		Unit:        Unit{"bitmask", "advanced", "Assign work at minimum cost", "Bitmask dynamic programming", 45},
		Concept:     "Different orders of assigning earlier workers can leave exactly the same jobs available. Merge those overlapping subproblems by representing the chosen jobs as bits of an integer. Bit j is set when job j has been taken. A state with i set bits assigns the next job to worker i. Cache the minimum remaining cost for each state.",
		Walkthrough: []string{"With costs [[8, 3], [4, 9]], the initial mask is 00. Worker 0 can take either job.", "Choose job 0. The mask is 01, so worker 1 must take job 1. This route costs 8 + 9 = 17.", "Choose job 1 instead. Mask 10 leaves job 0, for 3 + 4 = 7. Both paths finish at mask 11 with remaining cost zero."},
		Trace:       Trace{[]string{"First job", "Mask path", "Total cost"}, [][]string{{"None", "00", "—"}, {"0", "01 → 11", "17"}, {"1", "10 → 11", "7"}}},
		Pitfall:     "A locally cheap job may be essential to a later worker. Include every unused job as a candidate and cache only after finding the minimum.",
		Check:       Check{"With three jobs and mask 101 in binary, which worker acts next and which job remains?", []string{"Worker 2, job 1", "Worker 1, job 2", "Worker 2, job 0"}, 0, "Bits zero and two are occupied. Two workers have assignments and only the middle job remains."},
		Problem:     "cost is an n × n matrix with 0 ≤ n ≤ 9 and nonnegative integer entries up to 1000. Worker i must take exactly one job j at cost[i][j]. Every job must be used once. Return the minimum total cost.",
		Parameters:  "cost",
		Tests:       []Case{{"[[[8,3],[4,9]]]", "7", "Cross assignment"}, {"[[]]", "0", "No assignments"}, {"[[[6]]]", "6", "Single pair"}, {"[[[1,2],[1,99]]]", "3", "Local choice is misleading"}, {"[[[9,2,7],[6,4,3],[5,8,1]]]", "9", "Three workers"}, {"[[[0,0],[0,0]]]", "0", "Zero is a valid cached cost"}},
		Hints:       []string{"Draw the assignment tree. Which paths leave the same set of jobs for the remaining workers?", "Use 1 << j to identify a job. mask & bit tests membership and mask | bit adds the job.", "Recurse on (i + 1, mask | bit) for every free j and minimize cost[i][j] plus its result. Cache by mask because it determines i."},
		Explanation: "After i assignments, the remaining work depends only on which jobs are occupied. Choosing one free job covers each possible next action exactly once. Memoization reuses the optimum whenever another permutation reaches that same state.",
		Python: `def solve(cost):
    n = len(cost)
    memo = {}
    def visit(i, mask):
        if i == n:
            return 0
        if mask not in memo:
            best = 10**9
            for j in range(n):
                bit = 1 << j
                if not (mask & bit):
                    best = min(best, cost[i][j] + visit(i + 1, mask | bit))
            memo[mask] = best
        return memo[mask]
    return visit(0, 0)`,
		JavaScript: `function solve(cost) {
  const n = cost.length, memo = new Map();
  function visit(i, mask) {
    if (i === n) return 0;
    if (memo.has(mask)) return memo.get(mask);
    let best = Infinity;
    for (let j = 0; j < n; j++) {
      const bit = 1 << j;
      if (!(mask & bit)) {
        best = Math.min(best, cost[i][j] + visit(i + 1, mask | bit));
      }
    }
    memo.set(mask, best);
    return best;
  }
  return visit(0, 0);
}`,
		Cost:      "O(n × 2ⁿ) time and O(2ⁿ) stored states plus O(n) recursion depth. This is practical for small n.",
		Extension: "Store the winning job for each mask and reconstruct one optimal assignment. How should equal costs break ties?",
		LeetCode:  "maximum-compatibility-score-sum",
	},
	{
		Unit:        Unit{"interval-dp", "advanced", "Plan the final merge", "Interval dynamic programming", 45},
		Concept:     "Some choices change the neighborhood and make it hard to reason forward. Think about the last operation instead. If only adjacent groups can merge, the last merge of a range must join two contiguous subranges. The cost of the final join is fixed by their total. Try each split and reuse the optimal costs of its two sides.",
		Walkthrough: []string{"For [3, 2, 4], each single item costs zero to finish. Adjacent pairs cost 5 and 6.", "The last merge costs 9 in either case. Splitting after 3 gives 0 + 6 + 9 = 15.", "Splitting after 2 gives 5 + 0 + 9 = 14. Building the table in increasing width makes both smaller answers available."},
		Trace:       Trace{[]string{"Split after", "First merge", "Total cost"}, [][]string{{"Start", "5 or 6", "—"}, {"3", "2 + 4", "15"}, {"2", "3 + 2", "14"}}},
		Pitfall:     "Only adjacent groups may merge. Choosing two globally smallest values can illegally skip the items between them.",
		Check:       Check{"When computing a range of width 5, which subproblems must already be solved?", []string{"Only width 4", "Every shorter width", "All longer widths"}, 1, "Each legal split produces two shorter ranges. Their widths can be any pair summing to 5."},
		Problem:     "Merge adjacent piles until one remains. A merge of sizes a and b costs a + b and creates a single pile of that size. Return the minimum total cost. The list has at most 25 positive integer piles, each at most 100. Empty input costs zero.",
		Parameters:  "piles",
		Tests:       []Case{{"[[3,2,4]]", "14", "Choose the last split"}, {"[[]]", "0", "No piles"}, {"[[8]]", "0", "Already complete"}, {"[[5,2]]", "7", "One join"}, {"[[3,2,4,1]]", "20", "Two balanced joins"}, {"[[1,100,1]]", "203", "Cannot merge across the middle"}},
		Hints:       []string{"If you knew where the final two groups met, their earlier merges could be optimized independently.", "Let dp[i][j] describe the half-open interval [i, j). Use a prefix array for the cost of the entire interval.", "For widths from 2 through n, minimize dp[i][k] + dp[k][j] over i < k < j. Add prefix[j] − prefix[i] once."},
		Explanation: "Every legal final join splits the original interval into a left and a right group. Earlier merges stay on one side of that split, so replacing either side by its optimum cannot hurt. Minimizing over all splits therefore covers an optimal plan.",
		Python: `def solve(piles):
    n = len(piles)
    prefix = [0]
    for x in piles:
        prefix.append(prefix[-1] + x)
    dp = [[0] * (n + 1) for _ in range(n + 1)]
    for width in range(2, n + 1):
        for i in range(n - width + 1):
            j = i + width
            best = 10**9
            for k in range(i + 1, j):
                best = min(best, dp[i][k] + dp[k][j])
            dp[i][j] = best + prefix[j] - prefix[i]
    return dp[0][n]`,
		JavaScript: `function solve(piles) {
  const n = piles.length, prefix = [0];
  for (const x of piles) prefix.push(prefix.at(-1) + x);
  const dp = Array.from({length: n + 1}, () => Array(n + 1).fill(0));
  for (let width = 2; width <= n; width++) {
    for (let i = 0; i + width <= n; i++) {
      const j = i + width;
      let best = Infinity;
      for (let k = i + 1; k < j; k++) {
        best = Math.min(best, dp[i][k] + dp[k][j]);
      }
      dp[i][j] = best + prefix[j] - prefix[i];
    }
  }
  return dp[0][n];
}`,
		Cost:      "O(n³) time for O(n²) ranges and O(n) splits each. O(n²) memory for the table.",
		Extension: "Store the best split of every interval and describe an optimal merge order. Which subproblem do you output first?",
		LeetCode:  "minimum-cost-to-cut-a-stick",
	},
}
