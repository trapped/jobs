package training

var beginner = []Lesson{
	{
		Unit:        Unit{"running-total", "beginner", "Track a running balance", "Loops and complexity", 12},
		Concept:     "An array is an ordered list. A loop visits one item at a time. Instead of storing every intermediate answer, keep just what the next step needs. An invariant is a claim that stays true after every step. Here, total is the sum of everything seen so far and low is the smallest total seen so far. One visit per item means linear time, written O(n). A fixed number of variables means constant extra space, O(1).",
		Walkthrough: []string{"Start at 0. For changes [4, -7, 2], set total = 0 and low = 0.", "Add 4. The balance is 4 and the lowest point is still 0.", "Add -7. The balance drops to -3. Record -3 as the new low.", "Add 2. The balance recovers to -1. The lowest point remains -3."},
		Trace:       Trace{[]string{"Change", "Total", "Low"}, [][]string{{"Start", "0", "0"}, {"+4", "4", "0"}, {"−7", "−3", "−3"}, {"+2", "−1", "−3"}}},
		Pitfall:     "The smallest change is not the smallest balance. Add each change before comparing. Include the starting balance.",
		Check:       Check{"If the input doubles in length, how many loop visits will this approach make?", []string{"The same number", "Twice as many", "Four times as many"}, 1, "One visit per item makes the work proportional to the length. The two variables do not grow."},
		Problem:     "You start with a balance of 0. Apply the integers in changes in order. Return the lowest balance ever reached, including the starting point. An empty list is allowed.",
		Parameters:  "changes",
		Tests:       []Case{{"[[4,-7,2]]", "-3", "A dip followed by recovery"}, {"[[]]", "0", "No changes"}, {"[[2,3]]", "0", "The starting balance counts"}, {"[[-4,-3,9,-2]]", "-7", "Two losses in a row"}, {"[[0,-2,2,-5]]", "-5", "A later low"}},
		Hints:       []string{"Draw a line with the balance after each step. Circle the lowest point.", "Keep two numbers, the current balance and the minimum so far. Both start at zero.", "For each change, update total first. Set low to the smaller of low and total. Return low after the loop."},
		Explanation: "Before the first change the only balance is zero. Each step creates exactly one new balance, so comparing it with the previous minimum covers every possibility. Returning after the loop also handles the empty case.",
		Python: `def solve(changes):
    total = low = 0
    for change in changes:
        total += change
        low = min(low, total)
    return low`,
		JavaScript: `function solve(changes) {
  let total = 0, low = 0;
  for (const change of changes) {
    total += change;
    low = Math.min(low, total);
  }
  return low;
}`,
		Cost:      "O(n) time and O(1) extra space. Keeping the full history would take O(n) space.",
		Extension: "Return the first step where the minimum occurred. Should a tie update the answer?",
		LeetCode:  "find-the-highest-altitude",
	},
	{
		Unit:        Unit{"frequency", "beginner", "Find the first unique label", "Strings and hash maps", 15},
		Concept:     "A map associates each key with a value. It lets us look up a count without scanning the whole input again. A first pass gathers information about the entire string. A second pass uses the original order to choose the earliest valid answer. Two consecutive linear passes still take linear time.",
		Walkthrough: []string{"Read 'cacao'. Start with an empty map. The first c gets count 1.", "After c, a, c, a, o the counts are c → 2, a → 2, o → 1.", "Scan the string from the front. Both c and a have duplicates, so the first unique label is o at index 4. Indices start at 0."},
		Trace:       Trace{[]string{"Pass", "Counts", "Result"}, [][]string{{"Read c", "c 1", "—"}, {"Count all", "c 2, a 2, o 1", "—"}, {"Scan again", "o 1", "Index 4"}}},
		Pitfall:     "A character seen once so far may repeat later. Finish counting before deciding.",
		Check:       Check{"For 'swiss', which index is the first with count one?", []string{"0", "2", "1"}, 2, "The s at 0 recurs. Both w and i are unique, and w comes first at 1."},
		Problem:     "Given a string of lowercase English letters, return the zero-based index of the first letter that appears exactly once. Return -1 if there is none.",
		Parameters:  "labels",
		Tests:       []Case{{`["cacao"]`, "4", "A unique letter at the end"}, {`[""]`, "-1", "Empty string"}, {`["abba"]`, "-1", "Every letter repeats"}, {`["swiss"]`, "1", "Multiple unique letters"}, {`["z"]`, "0", "Zero is a valid index"}, {`["abbacdd"]`, "4", "Late duplicates"}},
		Hints:       []string{"Knowing the count of each letter would make the final scan easy.", "Store counts in a dictionary or Map. A missing key starts at zero.", "Walk the original string a second time and return the first index whose count is 1. Put -1 after the loop."},
		Explanation: "The first scan establishes exact frequencies. The second visits positions in increasing order and stops as soon as the frequency is one, so no earlier position can qualify.",
		Python: `def solve(labels):
    counts = {}
    for ch in labels:
        counts[ch] = counts.get(ch, 0) + 1
    for i, ch in enumerate(labels):
        if counts[ch] == 1:
            return i
    return -1`,
		JavaScript: `function solve(labels) {
  const counts = new Map();
  for (const ch of labels) {
    counts.set(ch, (counts.get(ch) ?? 0) + 1);
  }
  for (let i = 0; i < labels.length; i++) {
    if (counts.get(labels[i]) === 1) return i;
  }
  return -1;
}`,
		Cost:      "O(n) expected time and O(k) space for k different letters, at most 26 here.",
		Extension: "How would you decide if two strings are rearrangements of each other without sorting?",
		LeetCode:  "valid-anagram",
	},
	{
		Unit:        Unit{"two-pointers", "beginner", "Pair up sorted weights", "Two pointers", 15},
		Concept:     "Trying every pair takes roughly n² comparisons. If numbers are sorted, a comparison can eliminate a whole row of pairs. Put one pointer on the lightest remaining item and the other on the heaviest. A sum below the target rules out the lighter item even with its best possible partner.",
		Walkthrough: []string{"Look for 10 in [1, 3, 5, 7, 11]. The extremes add to 12.", "Every partner for 11 weighs at least 1, so discard 11. Now 1 + 7 is too small.", "Nothing remaining can make 1 work. Move the left pointer to 3. The pair 3 + 7 reaches 10."},
		Trace:       Trace{[]string{"Left", "Right", "Sum", "Target 10"}, [][]string{{"1", "11", "12", "Too high"}, {"1", "7", "8", "Too low"}, {"3", "7", "10", "Found"}}},
		Pitfall:     "Stop when pointers meet. Using the same item twice would turn a single 5 into a false match for 10.",
		Check:       Check{"When the current sum is too small, what can you discard?", []string{"The left item", "The right item", "Both items"}, 0, "Even the largest remaining partner was too small for the left item. The right item could still work with a larger left one."},
		Problem:     "weights is a list of integers in nondecreasing order. Return true if two distinct positions sum to target. Otherwise return false. Equal weights at different positions are allowed.",
		Parameters:  "weights, target",
		Tests:       []Case{{"[[1,3,5,7,11],10]", "true", "Narrow both ends"}, {"[[5],10]", "false", "No reuse"}, {"[[5,5],10]", "true", "Equal values, different positions"}, {"[[-8,-2,1,7],-1]", "true", "Negative weights"}, {"[[1,3,8],7]", "false", "No pair"}, {"[[],0]", "false", "Empty list"}},
		Hints:       []string{"Start at the smallest and largest weights. What does their sum rule out?", "Move the left end rightward to increase a small sum. Move the right end leftward to decrease a large sum.", "Loop while left < right. Return true on equality and false only when the interval is exhausted."},
		Explanation: "Each pointer movement discards an item that provably cannot be in a valid pair in the remaining range. Since the range shrinks at every miss, the search terminates after at most n − 1 comparisons for a nonempty list.",
		Python: `def solve(weights, target):
    left, right = 0, len(weights) - 1
    while left < right:
        total = weights[left] + weights[right]
        if total == target:
            return True
        if total < target:
            left += 1
        else:
            right -= 1
    return False`,
		JavaScript: `function solve(weights, target) {
  let left = 0, right = weights.length - 1;
  while (left < right) {
    const total = weights[left] + weights[right];
    if (total === target) return true;
    if (total < target) left++;
    else right--;
  }
  return false;
}`,
		Cost:      "O(n) time, O(1) space. Sorting first would add O(n log n) time on unsorted input.",
		Extension: "For unsorted input, trade space for speed by storing the values you have seen. When do you check the complement?",
		LeetCode:  "two-sum",
	},
	{
		Unit:        Unit{"prefix", "beginner", "Answer range totals", "Prefix sums", 18},
		Concept:     "Repeated range questions are expensive when each answer scans the range. Precompute the total before each index. Subtracting two such totals cancels exactly the part before the range. A half-open interval [left, right) includes left and excludes right, so it has length right − left.",
		Walkthrough: []string{"For [3, -1, 6, 2], begin with a prefix array [0] representing zero elements.", "Append the running totals to get [0, 3, 2, 8, 10]. The prefix array is one item longer.", "For [1, 3), subtract prefix[1] from prefix[3]. The result is 8 − 3 = 5, exactly -1 + 6."},
		Trace:       Trace{[]string{"Action", "Prefix totals", "Answer"}, [][]string{{"Start", "[0]", "—"}, {"Build", "[0, 3, 2, 8, 10]", "—"}, {"Query [1, 3)", "8 − 3", "5"}}},
		Pitfall:     "Decide whether the right end is included before writing the formula. Here, adding one would include a value outside the request.",
		Check:       Check{"What is the sum over [2, 2)?", []string{"The element at 2", "0", "The first two elements"}, 1, "Both prefix totals are the same. A half-open interval with equal endpoints is empty."},
		Problem:     "Given integer values and a list of [left, right] queries, return the sums of values[left:right] in order. The right endpoint is excluded. Each query satisfies 0 ≤ left ≤ right ≤ len(values).",
		Parameters:  "values, queries",
		Tests:       []Case{{"[[3,-1,6,2],[[1,3],[0,4]]]", "[5,10]", "Several ranges"}, {"[[5],[[0,0],[0,1],[1,1]]]", "[0,5,0]", "Empty ranges at either end"}, {"[[],[[0,0]]]", "[0]", "Empty input"}, {"[[-4,-2,1],[[1,3],[0,2]]]", "[-1,-6]", "Negative totals"}, {"[[1,2],[]]", "[]", "No queries"}},
		Hints:       []string{"What information would answer every question that starts at 0?", "Store prefix[0] = 0, then append the previous total plus each value.", "Use prefix[right] − prefix[left] once per query."},
		Explanation: "Each prefix[k] sums exactly the first k values. The difference removes all values before left and leaves every requested item up to right exclusively.",
		Python: `def solve(values, queries):
    prefix = [0]
    for x in values:
        prefix.append(prefix[-1] + x)
    return [prefix[r] - prefix[l] for l, r in queries]`,
		JavaScript: `function solve(values, queries) {
  const prefix = [0];
  for (const x of values) {
    prefix.push(prefix[prefix.length - 1] + x);
  }
  return queries.map(([l, r]) => prefix[r] - prefix[l]);
}`,
		Cost:      "O(n + q) time and O(n) working space for q queries, excluding the q answers.",
		Extension: "Can you find an index whose left and right totals are equal using only the grand total and a running sum?",
		LeetCode:  "find-pivot-index",
	},
	{
		Unit:        Unit{"fixed-window", "beginner", "Choose a busy stretch", "Fixed sliding window", 18},
		Concept:     "Two adjacent blocks of k items share k − 1 values. If an aggregate can be undone, slide the window by removing the departing value and adding the incoming value. This turns repeated scans of nearly identical data into one pass.",
		Walkthrough: []string{"Choose 3 consecutive days in [2, -1, 5, 1, 3]. The first window sums to 6.", "Slide right. Remove 2 and add 1. Now the sum is 5, so the best remains 6.", "Remove -1 and add 3. The sum rises to 9, the new best."},
		Trace:       Trace{[]string{"Window", "Total", "Best"}, [][]string{{"[2, −1, 5]", "6", "6"}, {"[−1, 5, 1]", "5", "6"}, {"[5, 1, 3]", "9", "9"}}},
		Pitfall:     "Starting the best sum at zero invents a winning empty block when every valid sum is negative.",
		Check:       Check{"When index i enters a window of width k, which index leaves?", []string{"i − 1", "i − k + 1", "i − k"}, 2, "The previous window started at i − k and ended at i − 1."},
		Problem:     "Return the maximum possible sum of exactly k consecutive daily changes. days contains integers, including losses. Assume 1 ≤ k ≤ len(days).",
		Parameters:  "days, k",
		Tests:       []Case{{"[[2,-1,5,1,3],3]", "9", "Best at the end"}, {"[[-4,-1,-8],2]", "-5", "Only negative windows"}, {"[[9,1,2],1]", "9", "Window of one"}, {"[[2,5,-4],3]", "3", "Whole input"}, {"[[3,4,0,9,2,1],2]", "11", "Best in the middle"}},
		Hints:       []string{"Calculate the first block once and treat it as the current winner.", "Each slide changes only two positions.", "For i from k through the last index, add days[i] − days[i − k] to the sum and compare with the best."},
		Explanation: "The first sum establishes a valid candidate. Each update transforms one complete k-day sum into the next. Every possible starting day appears exactly once.",
		Python: `def solve(days, k):
    current = 0
    for i in range(k):
        current += days[i]
    best = current
    for i in range(k, len(days)):
        current += days[i] - days[i-k]
        best = max(best, current)
    return best`,
		JavaScript: `function solve(days, k) {
  let current = 0;
  for (let i = 0; i < k; i++) current += days[i];
  let best = current;
  for (let i = k; i < days.length; i++) {
    current += days[i] - days[i - k];
    best = Math.max(best, current);
  }
  return best;
}`,
		Cost:      "O(n) time and O(1) space. Slicing each window would cost O(nk) in the worst case.",
		Extension: "Keep the starting index too. If there is a tie, return the earliest block.",
		LeetCode:  "maximum-average-subarray-i",
	},
	{
		Unit:        Unit{"stack", "beginner", "Check nested tags", "Stacks", 20},
		Concept:     "A stack removes the most recently added item first. Nested work follows the same rule. A closing tag must finish the innermost open tag. A counter alone can tell how many are open, but loses their order and type.",
		Walkthrough: []string{"Read 'ABba'. A opens a block. Push its expected closer a.", "B opens inside A. The stack of expected closers is now [a, b].", "The next b matches the top. Pop b. The next expected closer is now a.", "The final a matches. Pop it and the stack is empty. In 'ABab', the third character would conflict with b."},
		Trace:       Trace{[]string{"Read", "Operation", "Closers"}, [][]string{{"A", "Push a", "[a]"}, {"B", "Push b", "[a, b]"}, {"b", "Pop b", "[a]"}, {"a", "Pop a", "[]"}}},
		Pitfall:     "An empty stack before a closing tag is a failure. A nonempty stack after the last tag is also a failure.",
		Check:       Check{"Which extra information does a stack keep compared with two counters?", []string{"Which closer must arrive next", "How many letters are in the input", "Whether the input length is even"}, 0, "Counts cannot distinguish ABab from ABba. The next valid closer depends on nesting order."},
		Problem:     "The string tags contains only A, B, a and b. Capitals open blocks and matching lowercase letters close them. Return whether all blocks close in reverse nesting order. Separate consecutive blocks and the empty string are valid.",
		Parameters:  "tags",
		Tests:       []Case{{`["ABba"]`, "true", "Nested pair"}, {`["ABab"]`, "false", "Crossed pairs"}, {`["AaBb"]`, "true", "Separate blocks"}, {`["aA"]`, "false", "Orphan closer"}, {`["AaB"]`, "false", "Missing closer"}, {`[""]`, "true", "Empty string"}},
		Hints:       []string{"Write the list of open blocks for every prefix of the string.", "Push the expected lowercase letter whenever you read a capital.", "For a closer, reject an empty stack or a different top. Otherwise pop. Check emptiness after the loop."},
		Explanation: "The stack contains the pending closers from outermost to innermost. Matching the last one maintains correct nesting. An empty stack at the end proves every opening was matched.",
		Python: `def solve(tags):
    pending = []
    for tag in tags:
        if tag in 'AB':
            pending.append(tag.lower())
        elif not pending or pending.pop() != tag:
            return False
    return not pending`,
		JavaScript: `function solve(tags) {
  const pending = [];
  for (const tag of tags) {
    if (tag === 'A' || tag === 'B') pending.push(tag.toLowerCase());
    else if (pending.pop() !== tag) return false;
  }
  return pending.length === 0;
}`,
		Cost:      "O(n) time. O(d) extra space for maximum nesting depth d, at most n.",
		Extension: "Allow ordinary text between tags and report the first invalid index instead of a boolean.",
		LeetCode:  "valid-parentheses",
	},
	{
		Unit:        Unit{"lower-bound", "beginner", "Find the first eligible slot", "Binary search", 20},
		Concept:     "Binary search works whenever a condition changes from false to true at most once. In sorted data, 'value ≥ target' has that property. Maintain a half-open range [lo, hi). Values before lo fail and values at or after hi pass. Each comparison halves what remains unknown.",
		Walkthrough: []string{"Search for the first value ≥ 5 in [2, 5, 5, 8]. Begin at lo = 0, hi = 4.", "Index 2 passes. Set hi = 2 so that an earlier answer stays possible.", "Index 1 passes too, giving hi = 1. Index 0 fails, so lo = 1.", "Both boundaries meet at 1. This is the first eligible index."},
		Trace:       Trace{[]string{"Index tested", "lo", "hi"}, [][]string{{"Start", "0", "4"}, {"2 passes", "0", "2"}, {"1 passes, 0 fails", "1", "1"}, {"Return 1", "1", "1"}}},
		Pitfall:     "Returning immediately on equality may choose a later duplicate. Preserve the passing midpoint as the upper boundary.",
		Check:       Check{"Why move lo to mid + 1 after a failed test?", []string{"It skips a passing value", "The midpoint and everything before it fail", "All later values must pass"}, 1, "The sorted order rules out all earlier indices. Discarding mid also guarantees progress."},
		Problem:     "slots is sorted in nondecreasing order. Return the first index whose value is at least target, or len(slots) if no value qualifies. Do not use a built-in search function.",
		Parameters:  "slots, target",
		Tests:       []Case{{"[[2,5,5,8],5]", "1", "First duplicate"}, {"[[1,3,8],4]", "2", "Gap between values"}, {"[[1,2],3]", "2", "Past the end"}, {"[[],6]", "0", "Empty list"}, {"[[-2,0],-4]", "0", "Before the start"}, {"[[0],0]", "0", "One element"}},
		Hints:       []string{"Make a row of false and true values for the test slots[i] ≥ target.", "Use lo = 0 and hi = len(slots). The end index is a valid result.", "While lo < hi, examine the floor midpoint. On success move hi to mid. Otherwise move lo to mid + 1."},
		Explanation: "At each step every position strictly below lo is known too small. Every in-bounds position from hi onward is known large enough. When the unknown interval is empty, the boundaries give the first valid position or the end sentinel.",
		Python: `def solve(slots, target):
    lo, hi = 0, len(slots)
    while lo < hi:
        mid = (lo + hi) // 2
        if slots[mid] < target:
            lo = mid + 1
        else:
            hi = mid
    return lo`,
		JavaScript: `function solve(slots, target) {
  let lo = 0, hi = slots.length;
  while (lo < hi) {
    const mid = Math.floor((lo + hi) / 2);
    if (slots[mid] < target) lo = mid + 1;
    else hi = mid;
  }
  return lo;
}`,
		Cost:      "O(log n) comparisons for nonempty input and O(1) space. Halving 1,024 choices takes about ten steps.",
		Extension: "How would you find the first value strictly greater than target and count its occurrences using the two boundaries?",
		LeetCode:  "find-first-and-last-position-of-element-in-sorted-array",
	},
	{
		Unit:        Unit{"merge", "beginner", "Combine sorted feeds", "Merging sorted sequences", 20},
		Concept:     "To combine two sorted streams you need only their next unread items. The smaller of the two is the smallest remaining item anywhere. Move that stream forward and repeat. This operation is the central step of merge sort.",
		Walkthrough: []string{"Merge [1, 4, 4] and [2, 4, 7]. The candidates 1 and 2 give 1.", "Compare 4 and 2. Choose 2. Equal 4s come next. Prefer the left stream on a tie.", "After taking both left 4s the right stream still has [4, 7]. Append it to get [1, 2, 4, 4, 4, 7]."},
		Trace:       Trace{[]string{"Left remaining", "Right remaining", "Output"}, [][]string{{"[4, 4]", "[2, 4, 7]", "[1]"}, {"[4, 4]", "[4, 7]", "[1, 2]"}, {"[]", "[]", "[1, 2, 4, 4, 4, 7]"}}},
		Pitfall:     "Advancing both pointers on a tie loses an item unless you also output both. Remember the unread tail.",
		Check:       Check{"How many items should merging lists of lengths 3 and 5 produce?", []string{"5", "At most 7", "8"}, 2, "Merging preserves multiplicity, so every input item contributes one output item."},
		Problem:     "Return a new sorted list containing all timestamps from two nondecreasing integer lists a and b. Keep duplicates. Use a linear pass without calling a sorting function.",
		Parameters:  "a, b",
		Tests:       []Case{{"[[1,4,4],[2,4,7]]", "[1,2,4,4,4,7]", "Ties across feeds"}, {"[[],[3]]", "[3]", "Left empty"}, {"[[],[]]", "[]", "Both empty"}, {"[[4,8],[1,2]]", "[1,2,4,8]", "Right finishes first"}, {"[[-4,-1,5],[-3,0]]", "[-4,-3,-1,0,5]", "Interleaving"}},
		Hints:       []string{"Track one unread index per feed.", "Append the smaller head and advance only the index you just used.", "When either input is finished, append all remaining items from the other in order."},
		Explanation: "The output stays sorted because each choice is the minimum of all unread values. Exactly one input position is consumed at each step. Bounds checks deal with one stream finishing early.",
		Python: `def solve(a, b):
    i = j = 0
    out = []
    while i < len(a) or j < len(b):
        if j == len(b) or (i < len(a) and a[i] <= b[j]):
            out.append(a[i])
            i += 1
        else:
            out.append(b[j])
            j += 1
    return out`,
		JavaScript: `function solve(a, b) {
  let i = 0, j = 0;
  const out = [];
  while (i < a.length || j < b.length) {
    if (j === b.length || (i < a.length && a[i] <= b[j])) out.push(a[i++]);
    else out.push(b[j++]);
  }
  return out;
}`,
		Cost:      "O(m + n) time and O(1) working space beyond the new result.",
		Extension: "If the first list has spare capacity at the end, can you merge from the back to avoid overwriting unread items?",
		LeetCode:  "merge-sorted-array",
	},
	{
		Unit:        Unit{"linked-cycle", "beginner", "Detect a redirect loop", "Linked lists and fast pointers", 22},
		Concept:     "A linked list stores a reference to the next node. In this exercise an index plays the role of a reference. Following two references moves twice as fast as following one. If the path loops, the faster pointer gains one position per round and eventually catches the other.",
		Walkthrough: []string{"In [1, 2, 3, 1], node 0 points to 1, then 2, then 3, then back to 1.", "Both start at 0. After one round slow = 1 and fast = 2. After two, slow = 2 and fast = 1.", "After three rounds both are at 3. On a cycle of length 3, the gap closes within three rounds once both are on it."},
		Trace:       Trace{[]string{"Round", "Slow", "Fast"}, [][]string{{"Start", "0", "0"}, {"1 → 2", "1 → 2", "2 → 1"}, {"3", "3", "3"}}},
		Pitfall:     "Check for -1 before dereferencing. In Python, indexing a list with -1 would silently access its last item.",
		Check:       Check{"Why compare pointers only after moving at least once?", []string{"Both start at the same node", "The first node cannot be in a cycle", "It removes the need to check the end"}, 0, "Equality at initialization says nothing about whether following links will return to a node."},
		Problem:     "links[i] is the next node after i, or -1 to stop. All other references are valid indices. Starting at node 0, return whether the path loops. Return false for an empty list. Ignore unreachable nodes.",
		Parameters:  "links",
		Tests:       []Case{{"[[1,2,3,1]]", "true", "Tail into cycle"}, {"[[-1]]", "false", "Single end"}, {"[[0]]", "true", "Self loop"}, {"[[1,-1,2]]", "false", "Unreachable cycle"}, {"[[]]", "false", "No nodes"}, {"[[2,-1,1]]", "false", "Odd path"}},
		Hints:       []string{"First imagine storing all visited indices. Can two travelers detect a repeat without that set?", "Move slow one link and fast two. Verify both steps for fast are available.", "If fast reaches -1 return false. If the pointers meet after a move return true."},
		Explanation: "With no cycle, fast reaches the end first. With a cycle, both pointers enter it after a finite prefix. Their relative distance changes by one modulo the loop length, so it must hit zero.",
		Python: `def solve(links):
    if not links:
        return False
    slow = fast = 0
    while fast != -1 and links[fast] != -1:
        slow = links[slow]
        fast = links[links[fast]]
        if slow == fast:
            return True
    return False`,
		JavaScript: `function solve(links) {
  if (!links.length) return false;
  let slow = 0, fast = 0;
  while (fast !== -1 && links[fast] !== -1) {
    slow = links[slow];
    fast = links[links[fast]];
    if (slow === fast) return true;
  }
  return false;
}`,
		Cost:      "O(n) time and O(1) extra space. A visited set is also linear time but needs O(n) memory.",
		Extension: "After a meeting, move one pointer back to the start. Walk both one step at a time. Where do they meet?",
		LeetCode:  "linked-list-cycle-ii",
	},
	{
		Unit:        Unit{"tree-depth", "beginner", "Measure a tree", "Recursion and binary trees", 22},
		Concept:     "Recursion solves a problem by asking for answers on smaller inputs. A binary tree is empty or consists of a root and two smaller trees. Define height in nodes. An empty tree has height zero. A nonempty tree adds its root to the height of its deeper child. Each call waits on a stack until its children finish.",
		Walkthrough: []string{"In [7, [3, [], []], []], the root is 7. Its left subtree is rooted at 3 and its right subtree is empty.", "The two children of 3 return 0. Node 3 returns 1 + max(0, 0) = 1.", "Back at 7 the two heights are 1 and 0, so the result is 2. The values 7 and 3 never enter the calculation."},
		Trace:       Trace{[]string{"Node", "Left", "Right", "Height"}, [][]string{{"7", "?", "0", "?"}, {"3", "0", "0", "1"}, {"7", "1", "0", "2"}}},
		Pitfall:     "Choose whether you count nodes or edges. A single leaf has one node and zero edges.",
		Check:       Check{"A node has subtrees of heights 2 and 4. What is its height in nodes?", []string{"6", "5", "4"}, 1, "A path below the root chooses one child. The longer path has four nodes, plus the root."},
		Problem:     "An empty tree is []. A node is [value, left, right] where left and right are trees. Return the number of nodes on a longest root-to-leaf path. Values are integers and nesting is at most 60.",
		Parameters:  "tree",
		Tests:       []Case{{"[[7,[3,[],[]],[]]]", "2", "One left child"}, {"[[]]", "0", "Empty tree"}, {"[[0,[],[]]]", "1", "Zero-valued leaf"}, {"[[2,[3,[],[]],[6,[],[1,[],[]]]]]", "3", "Longer right branch"}, {"[[1,[2,[3,[],[]],[]],[]]]", "3", "Longer left branch"}},
		Hints:       []string{"State the answer to an empty input first.", "Ask the same function for the two child heights at indices 1 and 2.", "Return 1 plus the larger child height after checking the base case."},
		Explanation: "The base case is exact. If both child calls return correct heights, the longest path through their parent has one extra node before the longer subtree. The input shrinks toward empty subtrees at each call.",
		Python: `def solve(tree):
    if not tree:
        return 0
    return 1 + max(solve(tree[1]), solve(tree[2]))`,
		JavaScript: `function solve(tree) {
  if (!tree.length) return 0;
  return 1 + Math.max(solve(tree[1]), solve(tree[2]));
}`,
		Cost:      "O(n) time for n nodes and O(h) call-stack space for height h. A skewed tree can make h as large as n.",
		Extension: "Try the same problem with a queue. Which structure uses more memory on a wide, shallow tree?",
		LeetCode:  "balanced-binary-tree",
	},
}
