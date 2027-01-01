package training

var intermediate = []Lesson{
	{
		Unit:        Unit{"unique-window", "intermediate", "Keep a window unique", "Variable sliding window", 25},
		Concept:     "When the problem asks for a longest contiguous region satisfying a rule, ask whether removing items from the left can repair a violation. If the region was unique before adding a letter, only the new letter can be duplicated. Store its last index to jump directly past the duplicate.",
		Walkthrough: []string{"Read 'abba'. The first two letters form a valid window of length 2.", "The b at index 2 repeats the b at 1. Start the new window at index 2.", "The a at index 3 last appeared at index 0, outside the current window. Keep the left edge at 2. The best stays 2."},
		Trace:       Trace{[]string{"Index", "Start", "Window", "Best"}, [][]string{{"1", "0", "ab", "2"}, {"2", "2", "b", "2"}, {"3", "2", "ba", "2"}}},
		Pitfall:     "An earlier appearance outside the window must never move the left edge backward.",
		Check:       Check{"You start at index 5. The incoming letter last appeared at index 2. Where should the window start now?", []string{"2", "3", "5"}, 2, "That earlier index is already excluded. Taking the maximum of the old and proposed starts preserves uniqueness."},
		Problem:     "Return the length of the longest contiguous portion of text containing no repeated letters. The input contains lowercase English letters only and may be empty.",
		Parameters:  "text",
		Tests:       []Case{{`["abba"]`, "2", "Do not move left backward"}, {`[""]`, "0", "No letters"}, {`["abcadef"]`, "6", "Longest region ends at the last character"}, {`["xxxx"]`, "1", "One distinct character"}, {`["dvdf"]`, "3", "Overlapping candidates"}, {`["abcabcbb"]`, "3", "Multiple repairs"}},
		Hints:       []string{"For each right endpoint, find the earliest valid start.", "Store the last index of every letter. A duplicate in the window pushes the start one past it.", "Update left = max(left, last[letter] + 1) before replacing the stored index. Candidate length is right − left + 1."},
		Explanation: "A duplicate forces every valid start past its old index. The old left boundary already excludes every other conflict, so the maximum of these two boundaries is both sufficient and as early as possible.",
		Python: `def solve(text):
    last = {}
    left = best = 0
    for right, ch in enumerate(text):
        left = max(left, last.get(ch, -1) + 1)
        last[ch] = right
        best = max(best, right - left + 1)
    return best`,
		JavaScript: `function solve(text) {
  let left = 0, best = 0;
  const last = new Map();
  for (let right = 0; right < text.length; right++) {
    left = Math.max(left, (last.get(text[right]) ?? -1) + 1);
    last.set(text[right], right);
    best = Math.max(best, right - left + 1);
  }
  return best;
}`,
		Cost:      "O(n) expected time and O(k) space for k distinct letters.",
		Extension: "Allow at most two different letters, with repeats. What counts do you need when removing a letter?",
		LeetCode:  "fruit-into-baskets",
	},
	{
		Unit:        Unit{"intervals", "intermediate", "Count occupied minutes", "Sorting and intervals", 25},
		Concept:     "Sort intervals by their starting position. A later interval can only extend the right edge of the occupied region or start a new region. Track the furthest end reached so far and add only coverage beyond it. This sweep avoids allocating a slot for every minute.",
		Walkthrough: []string{"Sort [[5, 9], [1, 4], [2, 6]] to get [1, 4), [2, 6), [5, 9). The first adds 3 minutes.", "The second starts before 4, so it only adds 6 − 4 = 2.", "The last adds 9 − 6 = 3. Total coverage is 8 minutes."},
		Trace:       Trace{[]string{"Shift", "New minutes", "Total"}, [][]string{{"[1, 4)", "3", "3"}, {"[2, 6)", "2", "5"}, {"[5, 9)", "3", "8"}}},
		Pitfall:     "A contained interval must never shrink the right edge. Use the maximum of both ends.",
		Check:       Check{"The sweep already reaches minute 14. How much does [8, 10) add?", []string{"0", "2", "4"}, 0, "Both endpoints are within the covered region. The contribution cannot be negative."},
		Problem:     "Each shift [start, end] covers integer minutes from start up to but excluding end, with 0 ≤ start ≤ end. Shifts may overlap or arrive unsorted. Return the number of distinct occupied minutes.",
		Parameters:  "shifts",
		Tests:       []Case{{"[[[5,9],[1,4],[2,6]]]", "8", "Chain of overlaps"}, {"[[]]", "0", "No shifts"}, {"[[[2,10],[3,4],[9,12]]]", "10", "Contained shift"}, {"[[[1,3],[3,5],[9,9]]]", "4", "Touching and empty"}, {"[[[15,18],[1,2]]]", "4", "Gap between shifts"}, {"[[[0,6],[0,6]]]", "6", "Identical shifts"}},
		Hints:       []string{"Sort by start so that a gap can never be covered by an earlier unseen shift.", "The new part starts at the larger of the current start and the old frontier.", "Add max(0, end − max(start, frontier)). Update the frontier even when the new amount is zero."},
		Explanation: "Earlier shifts begin no later than the current one. If any earlier shift extends into it, coverage continues up to the largest prior end. Counting the remaining tail therefore counts every occupied minute exactly once.",
		Python: `def solve(shifts):
    total = frontier = 0
    for start, end in sorted(shifts):
        total += max(0, end - max(start, frontier))
        frontier = max(frontier, end)
    return total`,
		JavaScript: `function solve(shifts) {
  let total = 0, frontier = 0;
  for (const [start, end] of shifts.slice().sort((a, b) => a[0] - b[0])) {
    total += Math.max(0, end - Math.max(start, frontier));
    frontier = Math.max(frontier, end);
  }
  return total;
}`,
		Cost:      "O(n log n) time to sort and O(n) space for the sorted copy. The ordered sweep uses constant state.",
		Extension: "Return the actual disjoint ranges. Decide whether touching shifts should be joined.",
		LeetCode:  "merge-intervals",
	},
	{
		Unit:        Unit{"breadth-first", "intermediate", "Total each tree level", "Queues and breadth-first search", 25},
		Concept:     "A queue processes items in arrival order. In breadth-first search, children enter behind every unprocessed node of the current depth. Freeze the size of the current layer before expanding it, or build a separate list for the next layer.",
		Walkthrough: []string{"A tree has root 4, children 2 and 5, and a single grandchild 8 under 2. Start the frontier with the root.", "Level 0 sums to 4. Collect both children in a new frontier.", "Level 1 sums to 7. Only 8 moves forward. Level 2 sums to 8. The next frontier is empty."},
		Trace:       Trace{[]string{"Level done", "Next frontier", "Sums"}, [][]string{{"None", "[4]", "[]"}, {"0", "[2, 5]", "[4]"}, {"1 → 2", "[8] → []", "[4, 7, 8]"}}},
		Pitfall:     "Adding children to the list you are summing can mix two levels. Save the boundary first.",
		Check:       Check{"What makes a queue suitable for visiting by depth?", []string{"It sorts values", "Earlier arrivals leave first", "It automatically removes repeated nodes"}, 1, "Earlier arrivals in the current layer are processed before any children discovered later."},
		Problem:     "An empty binary tree is []. A node is [integer, left, right]. Return the sum of values at each depth as a list, beginning with the root. Empty children do not create a level.",
		Parameters:  "tree",
		Tests:       []Case{{"[[4,[2,[8,[],[]],[]],[5,[],[]]]]", "[4,7,8]", "Asymmetric tree"}, {"[[]]", "[]", "Empty tree"}, {"[[-3,[],[]]]", "[-3]", "Single negative value"}, {"[[1,[],[0,[],[3,[],[]]]]]", "[1,0,3]", "A zero level counts"}, {"[[0,[1,[],[]],[-1,[],[]]]]", "[0,0]", "Sums may cancel"}},
		Hints:       []string{"What if you already had a list containing exactly the nodes at one depth?", "For each node in that list, add its value and collect only nonempty children in another list.", "Begin with [tree] for a nonempty root. Append each level sum, then replace the frontier with the new list."},
		Explanation: "The initial frontier has exactly the root. Every child of a node at level d lies at d + 1 and has a unique parent, so the next list contains each node at the next depth exactly once.",
		Python: `def solve(tree):
    levels = []
    layer = [tree] if tree else []
    while layer:
        total = 0
        following = []
        for value, left, right in layer:
            total += value
            if left:
                following.append(left)
            if right:
                following.append(right)
        levels.append(total)
        layer = following
    return levels`,
		JavaScript: `function solve(tree) {
  const levels = [];
  let layer = tree.length ? [tree] : [];
  while (layer.length) {
    let total = 0;
    const next = [];
    for (const [value, left, right] of layer) {
      total += value;
      if (left.length) next.push(left);
      if (right.length) next.push(right);
    }
    levels.push(total);
    layer = next;
  }
  return levels;
}`,
		Cost:      "O(n) time and O(w) working space for a maximum width w, excluding the result.",
		Extension: "How would you find the shallowest leaf? Explain why you may stop at the first one you encounter.",
		LeetCode:  "minimum-depth-of-binary-tree",
	},
	{
		Unit:        Unit{"flood-fill", "intermediate", "Measure connected regions", "Depth-first search on grids", 28},
		Concept:     "A grid is a graph in disguise. Each land cell is a vertex with up to four edges. Start a search at an unvisited land cell, expanding until no connected land remains. Count the visited cells for that component, then resume the outside scan.",
		Walkthrough: []string{"For rows 110, 010, 001, start at (0, 0). Mark it as soon as it enters the stack.", "Reach (0, 1) and then (1, 1). No more side neighbors are land. This component has size 3.", "The cell (2, 2) touches only diagonally. Its component has size 1. The maximum is 3."},
		Trace:       Trace{[]string{"Start", "Cells found", "Largest so far"}, [][]string{{"(0, 0)", "1", "1"}, {"(0, 0)", "3", "3"}, {"(2, 2)", "1", "3"}}},
		Pitfall:     "Mark a cell when adding it to the stack. Otherwise two neighbors can schedule the same cell.",
		Check:       Check{"In a 2 × 2 square of land, why do you need a visited marker?", []string{"To preserve sorting", "To allow diagonal steps", "To prevent traveling around a cycle forever"}, 2, "Edges can be followed both ways. Marking each discovered vertex prevents repeated visits."},
		Problem:     "Given a rectangular grid of 0s and 1s, return the size of its largest group of 1s linked by shared sides. The grid may be empty. You may mark visited cells in the input.",
		Parameters:  "grid",
		Tests:       []Case{{"[[[1,1,0],[0,1,0],[0,0,1]]]", "3", "Diagonal is separate"}, {"[[]]", "0", "Empty grid"}, {"[[[0,0],[0,0]]]", "0", "All water"}, {"[[[1,1],[1,1]]]", "4", "Cycle of neighbors"}, {"[[[1,0,1,1,1]]]", "3", "Later group is bigger"}, {"[[[1],[1],[0],[1]]]", "2", "Narrow grid"}},
		Hints:       []string{"From a single land cell, list the four coordinates that might be part of the same region.", "Use a stack of coordinates and change 1 to 0 at discovery. Keep a separate size for this search.", "Scan all cells. At each 1, start a stack, count every pop, push unvisited in-bounds neighbors and update the best when empty."},
		Explanation: "Each traversal reaches precisely the land connected to its start. Marking on discovery prevents duplicate work and ensures future starts belong to distinct components.",
		Python: `def solve(grid):
    rows = len(grid)
    cols = len(grid[0]) if rows else 0
    best = 0
    for i in range(rows):
        for j in range(cols):
            if not grid[i][j]:
                continue
            stack = [(i, j)]
            grid[i][j] = 0
            size = 0
            while stack:
                r, c = stack.pop()
                size += 1
                for x, y in ((r-1,c), (r+1,c), (r,c-1), (r,c+1)):
                    if 0 <= x < rows and 0 <= y < cols and grid[x][y]:
                        grid[x][y] = 0
                        stack.append((x, y))
            best = max(best, size)
    return best`,
		JavaScript: `function solve(grid) {
  let best = 0;
  for (let i = 0; i < grid.length; i++) {
    for (let j = 0; j < grid[i].length; j++) {
      if (!grid[i][j]) continue;
      const stack = [[i,j]];
      grid[i][j] = 0;
      let size = 0;
      while (stack.length) {
        const [r,c] = stack.pop();
        size++;
        for (const [x,y] of [[r-1,c],[r+1,c],[r,c-1],[r,c+1]]) {
          if (grid[x]?.[y]) {
            grid[x][y] = 0;
            stack.push([x,y]);
          }
        }
      }
      best = Math.max(best, size);
    }
  }
  return best;
}`,
		Cost:      "O(rows × columns) time and worst-case stack space. A visited set preserves the original grid if mutation is forbidden.",
		Extension: "Count connected components instead of measuring their size. Where should you increment the count?",
		LeetCode:  "number-of-islands",
	},
	{
		Unit:        Unit{"backtracking", "intermediate", "Build all small teams", "Backtracking and pruning", 30},
		Concept:     "Backtracking builds a partial result, explores a choice, and restores the previous state. To generate combinations exactly once, require every new number to be larger than the last. Stop a branch early when there are fewer candidates left than empty places.",
		Walkthrough: []string{"Choose 2 from [1, 2, 3]. Start with 1. Try 2, record [1, 2], and undo the choice of 2.", "Try 3 in the same slot and record [1, 3]. Undo both choices.", "Choose 2 first. Only 3 can follow. Starting with 3 would leave no second candidate, so prune it."},
		Trace:       Trace{[]string{"First pick", "Second pick", "Teams so far"}, [][]string{{"1", "2", "1"}, {"1", "3", "2"}, {"2", "3", "3"}}},
		Pitfall:     "Store a copy of the current path when it is complete. Mutating a shared list later would change answers already recorded.",
		Check:       Check{"After choosing 2 then 4, what is the smallest eligible next ID?", []string{"5", "1", "4"}, 0, "Strictly increasing choices give each team one canonical representation and prohibit reuse."},
		Problem:     "Choose k distinct IDs from 1 through n. Return all teams in lexicographic order, with each team increasing. For k = 0 return one empty team. Assume 0 ≤ k ≤ n ≤ 8.",
		Parameters:  "n, k",
		Tests:       []Case{{"[3,2]", "[[1,2],[1,3],[2,3]]", "Ordered pairs"}, {"[3,0]", "[[]]", "Empty team"}, {"[3,3]", "[[1,2,3]]", "Use everyone"}, {"[4,1]", "[[1],[2],[3],[4]]", "Single slot"}, {"[4,3]", "[[1,2,3],[1,2,4],[1,3,4],[2,3,4]]", "Restore the path"}},
		Hints:       []string{"Draw a decision tree. Which IDs can follow the last one chosen?", "Track a path and next eligible ID. For each candidate, append it, recurse with candidate + 1, then pop.", "If need slots remain, the last possible starting candidate is n − need + 1. When need is 0, save a copy."},
		Explanation: "Every team has a unique increasing order. The search tries each possible next ID in ascending order, so it visits teams in lexicographic order. The upper bound discards only branches too short to finish.",
		Python: `def solve(n, k):
    out, path = [], []
    def visit(start):
        need = k - len(path)
        if need == 0:
            out.append(path[:])
            return
        for x in range(start, n - need + 2):
            path.append(x)
            visit(x + 1)
            path.pop()
    visit(1)
    return out`,
		JavaScript: `function solve(n, k) {
  const out = [], path = [];
  function visit(start) {
    const need = k - path.length;
    if (!need) {
      out.push(path.slice());
      return;
    }
    for (let x = start; x <= n - need + 1; x++) {
      path.push(x);
      visit(x + 1);
      path.pop();
    }
  }
  visit(1);
  return out;
}`,
		Cost:      "O(1 + k × C(n,k)) time including copies and O(k + 1) working space, excluding the combinations themselves.",
		Extension: "Now allow any size and require the sum of selected positive IDs to equal a target. Which branches can you prune?",
		LeetCode:  "combination-sum-iii",
	},
	{
		Unit:        Unit{"heap", "intermediate", "Keep the best k scores", "Min-heaps", 30},
		Concept:     "A min-heap keeps its smallest value at the root and every parent no larger than its children. For a stream of scores, keep only the k largest seen. The smallest of those k sets the threshold to beat. In a zero-based heap the children of i are 2i + 1 and 2i + 2. Inserting a value bubbles it up. Replacing the root may require moving it down.",
		Walkthrough: []string{"For scores [4, 9, 2, 8, 8] and k = 3, the first heap holds 2, 4 and 9 with 2 at the top.", "The first 8 displaces 2. Restore the heap. The new smallest retained score is 4.", "The second 8 displaces 4. We keep 8, 8 and 9. The third-largest score is 8."},
		Trace:       Trace{[]string{"Read", "Top three", "Minimum"}, [][]string{{"4, 9, 2", "2, 4, 9", "2"}, {"8", "4, 8, 9", "4"}, {"8", "8, 8, 9", "8"}}},
		Pitfall:     "A set loses repeated scores. Distinct finishers can have identical scores, and each occupies a place.",
		Check:       Check{"The heap already holds k items. A score below its minimum arrives. What should happen?", []string{"Replace the largest", "Ignore the score", "Increase k"}, 1, "All k retained items already beat the new score. It cannot change the answer."},
		Problem:     "Return the kth-largest integer in scores, counting duplicates as separate positions. Assume 1 ≤ k ≤ len(scores). Aim to store only k values, as if scores arrived one at a time.",
		Parameters:  "scores, k",
		Tests:       []Case{{"[[4,9,2,8,8],3]", "8", "Duplicates count"}, {"[[-4,-3,-9],1]", "-3", "Negative maximum"}, {"[[2,1,6],3]", "1", "Keep everything"}, {"[[5],1]", "5", "Single score"}, {"[[9,8,7,6,5],2]", "8", "All later scores are too low"}, {"[[1,2,3,4,5,6],4]", "3", "Repeated replacements"}},
		Hints:       []string{"If you already had the best k values, which one would be the answer?", "Keep their minimum accessible at the root. Python provides heapq. In JavaScript, represent the binary tree in an array.", "Push each item, then remove the smallest whenever the size exceeds k. Equivalently, replace the root only when the new value is larger."},
		Explanation: "Before the heap fills, retain every score. After that, removing the minimum from the old best k plus the incoming score leaves the new best k. The root is therefore the desired boundary. The JavaScript version builds a heap by bubbling up and restores it after replacement by sinking down.",
		Python: `def solve(scores, k):
    import heapq
    heap = []
    for score in scores:
        heapq.heappush(heap, score)
        if len(heap) > k:
            heapq.heappop(heap)
    return heap[0]`,
		JavaScript: `function solve(scores, k) {
  const heap = [];
  for (const x of scores) {
    if (heap.length < k) {
      let i = heap.length;
      while (i > 0) {
        const p = Math.floor((i - 1) / 2);
        if (heap[p] <= x) break;
        heap[i] = heap[p];
        i = p;
      }
      heap[i] = x;
    } else if (x > heap[0]) {
      let i = 0;
      while (2 * i + 1 < k) {
        let c = 2 * i + 1;
        if (c + 1 < k && heap[c + 1] < heap[c]) c++;
        if (heap[c] >= x) break;
        heap[i] = heap[c];
        i = c;
      }
      heap[i] = x;
    }
  }
  return heap[0];
}`,
		Cost:      "O(n log(k + 1)) time and O(k) space. A full sort costs O(n log n) time.",
		Extension: "Return the kth-largest score after every new arrival once k scores are available.",
		LeetCode:  "kth-largest-element-in-a-stream",
	},
	{
		Unit:        Unit{"monotone-stack", "intermediate", "Wait for a higher price", "Monotonic stacks", 25},
		Concept:     "For each day, searching forward for a higher price repeats work. Instead, keep a stack of days whose answer is unknown. The prices at those indices never increase from bottom to top. A higher price resolves a whole suffix of waiting days at once.",
		Walkthrough: []string{"For [5, 3, 3, 6], store index 0, then 1. The second 3 is equal, so push 2 as well.", "The price 6 beats 3 at index 2. The wait is 3 − 2 = 1. It also beats the 3 at index 1 and the 5 at index 0.", "The last day never sees a higher price. The waits are [3, 2, 1, 0]."},
		Trace:       Trace{[]string{"Action", "Pending indices", "Waits"}, [][]string{{"Read 5, 3, 3", "[0, 1, 2]", "[0, 0, 0]"}, {"6 resolves all", "[]", "[3, 2, 1]"}, {"Keep index 3", "[3]", "[3, 2, 1, 0]"}}},
		Pitfall:     "Use a strict comparison. An equal price cannot resolve an earlier day. Store indices so you can calculate distances.",
		Check:       Check{"Why is a loop that repeatedly pops from a stack still linear overall?", []string{"Each pop is free", "The stack never grows beyond one", "Each index is pushed and popped at most once"}, 2, "There can be at most n pushes and n pops across the entire scan, regardless of how they are distributed."},
		Problem:     "For every price return how many days pass before a strictly higher price first appears. Use 0 where no such day exists. The input is a list of integers.",
		Parameters:  "prices",
		Tests:       []Case{{"[[5,3,3,6]]", "[3,2,1,0]", "Resolve several days together"}, {"[[4,4,4]]", "[0,0,0]", "Equal prices"}, {"[[1,2,3]]", "[1,1,0]", "Immediate increase"}, {"[[6,2,5,3,7]]", "[4,1,2,1,0]", "Nested waits"}, {"[[]]", "[]", "Empty input"}},
		Hints:       []string{"Which earlier days can the current price answer right now?", "Keep unresolved indices on a stack. The top has the smallest pending price.", "While the current price is greater than the price at the top, pop j and write i − j into result[j]. Push i after the loop."},
		Explanation: "A day stays pending through all subsequent prices that fail to beat it. Lower or equal later prices sit above it. The first price high enough to beat it first clears any such blockers, then assigns its distance.",
		Python: `def solve(prices):
    waits = [0] * len(prices)
    stack = []
    for i, price in enumerate(prices):
        while stack and prices[stack[-1]] < price:
            j = stack.pop()
            waits[j] = i - j
        stack.append(i)
    return waits`,
		JavaScript: `function solve(prices) {
  const waits = Array(prices.length).fill(0);
  const stack = [];
  for (let i = 0; i < prices.length; i++) {
    while (stack.length && prices[stack.at(-1)] < prices[i]) {
      const j = stack.pop();
      waits[j] = i - j;
    }
    stack.push(i);
  }
  return waits;
}`,
		Cost:      "O(n) amortized total time, O(n) extra space in the decreasing case.",
		Extension: "What changes if the first day follows the last, and the search can wrap around at most once?",
		LeetCode:  "next-greater-element-ii",
	},
	{
		Unit:        Unit{"linear-dp", "intermediate", "Plan rest days", "One-dimensional dynamic programming", 28},
		Concept:     "Dynamic programming stores the answers to overlapping smaller problems. Define best(i) as the maximum reward from the first i days. An optimal plan either skips the last day or works it and skips the preceding day. This gives a recurrence using just two earlier answers, so a table can be compressed into two variables.",
		Walkthrough: []string{"For [4, 7, 4, 3], the best with no days is 0. After day one it is 4.", "At 7, choose max(4, 0 + 7) = 7. At the next 4, choose max(7, 4 + 4) = 8.", "At 3, choose max(8, 7 + 3) = 10. The winning plan uses the second and fourth days."},
		Trace:       Trace{[]string{"Day", "Take", "Skip", "Best"}, [][]string{{"1", "4", "0", "4"}, {"2 → 3", "7 → 8", "4 → 7", "7 → 8"}, {"4", "10", "8", "10"}}},
		Pitfall:     "A local choice of the biggest single day can block a better pair. Try [6, 10, 6].",
		Check:       Check{"If you work day i, which earlier prefix can you combine with it?", []string{"Days through i − 2", "Days through i − 1", "Only day i − 1"}, 0, "You must skip the previous day, but everything through i − 2 is still available."},
		Problem:     "rewards lists integer payoffs in day order. Choose any days to maximize total payoff without choosing consecutive days. You may choose no days. Return the maximum total.",
		Parameters:  "rewards",
		Tests:       []Case{{"[[4,7,4,3]]", "10", "Split the choices"}, {"[[6,10,6]]", "12", "Greedy trap"}, {"[[-2,-1]]", "0", "Skip all losses"}, {"[[]]", "0", "No days"}, {"[[9]]", "9", "One reward"}, {"[[1,2,3,1,9]]", "13", "Nonlocal optimum"}},
		Hints:       []string{"For the last day there are only two choices. What is left after each choice?", "Write best(i) = max(best(i − 1), best(i − 2) + reward[i − 1]).", "Start both previous answers at zero. Calculate the new maximum before shifting the two variables."},
		Explanation: "Every valid schedule either contains the last day or omits it. Taking the best among those two complete cases leaves no other candidate. Each smaller optimum is available when it is needed.",
		Python: `def solve(rewards):
    older = best = 0
    for reward in rewards:
        older, best = best, max(best, older + reward)
    return best`,
		JavaScript: `function solve(rewards) {
  let older = 0, best = 0;
  for (const reward of rewards) {
    const next = Math.max(best, older + reward);
    older = best;
    best = next;
  }
  return best;
}`,
		Cost:      "O(n) time and O(1) space for the optimal value. Recovering a plan is easier with the full table.",
		Extension: "Make the first and last days adjacent too. Split the problem into two linear cases.",
		LeetCode:  "house-robber-ii",
	},
	{
		Unit:        Unit{"greedy", "intermediate", "Cross the platforms", "Greedy reachability", 23},
		Concept:     "A greedy algorithm needs a reason why discarding alternatives is safe. When you can jump any distance up to a limit, reachable positions form a continuous prefix. Knowing its farthest endpoint is enough. Visiting each reachable platform extends that endpoint or leaves it unchanged.",
		Walkthrough: []string{"Start with reach = 0 on [2, 1, 3, 0, 0, 1]. Platform 0 makes positions 1 and 2 reachable.", "Platform 1 adds no new reach. Platform 2 extends the prefix to index 5.", "The last platform is inside the prefix. There is no need to choose or remember a particular path."},
		Trace:       Trace{[]string{"Index", "Jump limit", "Reach"}, [][]string{{"0", "2", "2"}, {"1 → 2", "1 → 3", "2 → 5"}, {"Goal 5", "—", "Reached"}}},
		Pitfall:     "Do not use the jump length of an unreachable platform. First check whether its index is inside the known prefix.",
		Check:       Check{"You have processed all indices through 3, and reach = 3. Can a huge jump at index 4 help?", []string{"Yes, if its value is at least 4", "No, you cannot reach it", "Only if index 3 holds zero"}, 1, "No processed index can reach 4. Nothing later can become reachable without first crossing that gap."},
		Problem:     "Start at index 0 of a nonempty array of nonnegative jump limits. From i you may move forward by any positive distance up to jumps[i]. Return whether you can reach the last index.",
		Parameters:  "jumps",
		Tests:       []Case{{"[[2,1,3,0,0,1]]", "true", "Bridge a gap"}, {"[[1,0,8]]", "false", "Unreachable big jump"}, {"[[0]]", "true", "Already there"}, {"[[3,2,1,0,4]]", "false", "Trapped at zero"}, {"[[2,0,0]]", "true", "Land exactly on the end"}},
		Hints:       []string{"Track an interval of reachable positions instead of choosing one landing place.", "Every processed reachable platform offers a new endpoint i + jumps[i].", "If i > reach, return false. Otherwise update reach with the larger endpoint. Finish successfully if every index was covered."},
		Explanation: "By induction the reachable positions after processing each platform form the prefix through reach. A new jump range begins inside it, so their union is also a prefix. A gap therefore proves failure.",
		Python: `def solve(jumps):
    reach = 0
    for i, limit in enumerate(jumps):
        if i > reach:
            return False
        reach = max(reach, i + limit)
    return True`,
		JavaScript: `function solve(jumps) {
  let reach = 0;
  for (let i = 0; i < jumps.length; i++) {
    if (i > reach) return false;
    reach = Math.max(reach, i + jumps[i]);
  }
  return true;
}`,
		Cost:      "O(n) time and O(1) extra space.",
		Extension: "Group reachable indices by the minimum number of jumps. When should you increment that count?",
		LeetCode:  "jump-game-ii",
	},
	{
		Unit:        Unit{"topology", "intermediate", "Schedule dependent tasks", "Topological order", 32},
		Concept:     "Model prerequisites as directed edges. A node's indegree is its number of unmet requirements. All nodes with zero indegree can run together. Remove their outgoing edges as they finish. Processing the queue in layers counts the earliest possible parallel rounds. A remaining cycle prevents completion.",
		Walkthrough: []string{"Tasks 0 and 1 both unlock 2, and 2 unlocks 3. The starting indegrees are [0, 0, 2, 1].", "Round one finishes 0 and 1. Decrement the count for 2 twice, making it eligible for round two.", "Round two finishes 2 and unlocks 3 for round three. All four tasks finished, so the answer is 3."},
		Trace:       Trace{[]string{"Round", "Ready", "Finished"}, [][]string{{"Start", "0, 1", "0"}, {"1", "2", "2"}, {"2 → 3", "3 → None", "3 → 4"}}},
		Pitfall:     "A queue that becomes empty can mean either success or deadlock. Compare the number processed with the total number of tasks.",
		Check:       Check{"Task X has two prerequisites. When should it enter the next layer?", []string{"After either prerequisite", "Only after an extra empty round", "When its remaining indegree reaches zero"}, 2, "Every predecessor must finish. The transition to zero happens once, as the last prerequisite is removed."},
		Problem:     "There are n tasks numbered 0 to n − 1. Each edge [a, b] means a must finish before b starts. Each task takes one round, with unlimited parallel work. Return the minimum rounds to finish everything, or -1 for a cycle. Zero tasks take zero rounds.",
		Parameters:  "n, edges",
		Tests:       []Case{{"[4,[[0,2],[1,2],[2,3]]]", "3", "Join two branches"}, {"[2,[[0,1],[1,0]]]", "-1", "Cycle"}, {"[4,[]]", "1", "All independent"}, {"[0,[]]", "0", "No tasks"}, {"[3,[[0,1],[2,2]]]", "-1", "Blocked component"}, {"[4,[[0,1],[1,2],[2,3]]]", "4", "Single chain"}},
		Hints:       []string{"Which tasks could start immediately if you counted incoming edges?", "Build outgoing neighbor lists and an array of incoming counts. Collect all initial zeroes.", "Process one layer at a time. Decrement successor counts and move newly ready nodes to the next layer. Reject unfinished work after the queue empties."},
		Explanation: "Every ready task can start immediately without delaying another. A new task becomes ready exactly after its latest prerequisite finishes. These layers achieve the earliest completion round for every reachable task. A nonempty blocked remainder contains a cycle.",
		Python: `def solve(n, edges):
    graph = [[] for _ in range(n)]
    degree = [0] * n
    for a, b in edges:
        graph[a].append(b)
        degree[b] += 1
    layer = [i for i in range(n) if degree[i] == 0]
    done = rounds = 0
    while layer:
        rounds += 1
        done += len(layer)
        following = []
        for u in layer:
            for v in graph[u]:
                degree[v] -= 1
                if degree[v] == 0:
                    following.append(v)
        layer = following
    return rounds if done == n else -1`,
		JavaScript: `function solve(n, edges) {
  const graph = Array.from({length: n}, () => []);
  const degree = Array(n).fill(0);
  for (const [a,b] of edges) {
    graph[a].push(b);
    degree[b]++;
  }
  let layer = [], done = 0, rounds = 0;
  for (let i = 0; i < n; i++) if (!degree[i]) layer.push(i);
  while (layer.length) {
    rounds++;
    done += layer.length;
    const next = [];
    for (const u of layer) {
      for (const v of graph[u]) if (--degree[v] === 0) next.push(v);
    }
    layer = next;
  }
  return done === n ? rounds : -1;
}`,
		Cost:      "O(n + e) time and space for n tasks and e prerequisite edges.",
		Extension: "Now give each task a different duration. Maintain the latest predecessor finish for every node.",
		LeetCode:  "parallel-courses-iii",
	},
}
