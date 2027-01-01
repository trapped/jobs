package training

import "slices"

// On returning to a lesson, apply the idea to a second example. Rotate the
// answer positions too. A saved draft must always see the same question,
// so the choice depends on completed attempts, never on a clock or a read.
func ForAttempt(l Lesson, attempts int32) Lesson {
	if l.Interview != nil {
		return cases[l.ID].lesson(attempts)
	}
	if attempts > 0 {
		variant := variations[l.ID][(attempts-1)%2]
		l.Tests = append(slices.Clone(l.Tests[1:]), variant)
	}
	if attempts%2 == 1 {
		l.Check = recall[l.ID]
	}
	l.Check = rotate(l.Check, int(attempts/2))
	return l
}

func rotate(q Check, n int) Check {
	shift := n % len(q.Options)
	if shift != 0 {
		opts := q.Options
		q.Options = slices.Concat(opts[shift:], opts[:shift])
		q.Correct = (q.Correct - int32(shift) + int32(len(opts))) % int32(len(opts))
	}
	return q
}

var recall = map[string]Check{
	"running-total":  {"Starting at zero, what is the lowest balance after changes [3, -5, 1]?", []string{"-2", "-5", "-1"}, 0, "The balances are 0, 3, -2 and -1. Compare balances after each change. The largest loss by itself gives the wrong answer."},
	"frequency":      {"You have counted every label. Why scan the original text again?", []string{"To sort labels alphabetically", "To add one to every count", "To select the first unique label in input order"}, 2, "A count tells you which labels are unique. Looking at the input from left to right preserves the order of occurrence."},
	"two-pointers":   {"In [1, 4, 4, 8] with target 8, which pair is valid?", []string{"The 8 alone", "The two 4s", "Neither"}, 1, "The positions must be distinct. Two equal values at different indices can form a pair."},
	"prefix":         {"The prefix totals, including the initial zero, are [0, 4, 6, 5, 8]. What is the sum over [1, 4)?", []string{"4", "8", "2"}, 0, "Subtract the sum before index 1 from the sum before index 4. That gives 8 − 4."},
	"fixed-window":   {"For [-8, -4, -2] and k = 2, why should the best sum start at the first full window?", []string{"Every window contains zero", "All valid sums may be negative", "The last day must be skipped"}, 1, "Zero would beat both -12 and -6 even though no valid window sums to zero."},
	"stack":          {"After reading AB in ABab, what goes wrong at the next letter?", []string{"Nothing, each tag has a pair", "A is already closed", "The inner B must close before A"}, 2, "The most recently opened block is B. The next valid closer is b, even if a would balance the outer block."},
	"lower-bound":    {"Search [2, 4, 4, 8] for the first value ≥ 4. At index 2 the test passes. What range still needs checking with a half-open search?", []string{"[0, 2)", "[3, 4)", "No range, return 2"}, 0, "Index 2 is a candidate upper boundary. Searching the earlier positions discovers index 1 without losing the candidate."},
	"merge":          {"While merging [1, 6] and [2, 3], the second list runs out first. What remains to do?", []string{"Start comparing from the beginning", "Append the remaining 6", "Return the three values already emitted"}, 1, "The rest of the nonempty list is sorted and follows all the values emitted so far."},
	"linked-cycle":   {"For links = [2, 1, -1], is a loop reachable from 0?", []string{"Yes, because 1 points to itself", "Yes, because the first link skips 1", "No, the path ends after node 2"}, 2, "Follow only links reachable from the starting node. The path is 0 → 2 → stop. Node 1 is disconnected."},
	"tree-depth":     {"A tree of n nodes has only left children. How many active recursive calls can the depth calculation need?", []string{"Proportional to n", "Always two", "Proportional to log n"}, 0, "The call stack follows the path to the leaf. Its depth depends on tree height, which can equal the number of nodes."},
	"unique-window":  {"In 'abba', when the final a arrives, the window already starts at index 2. How should the left boundary change?", []string{"Move it back to index 1", "Leave it at index 2", "Move it to index 4"}, 1, "The previous a is outside the window. Moving left backward would admit both b characters again."},
	"intervals":      {"After merging up to minute 8, how many new minutes does [5, 7) contribute?", []string{"Two", "Three", "Zero"}, 2, "This interval is entirely covered. Keep the existing right boundary at 8 so that a later interval cannot double count."},
	"breadth-first":  {"Three nodes wait in the queue at the start of a level. The first has two children. How many nodes should contribute to this level’s sum?", []string{"Three", "Five", "One"}, 0, "Save the original width. Enqueued children belong to the next depth, even though they are already in the queue."},
	"flood-fill":     {"In [[1, 0], [0, 1]], what is the largest connected region with side-only movement?", []string{"0", "1", "2"}, 1, "The two occupied cells touch only at a corner. Each forms a separate region of size one."},
	"backtracking":   {"A team still needs three members. Only two unused IDs remain. What should the search do?", []string{"Reuse one member", "Record the partial team", "Stop exploring this branch"}, 2, "No set of the remaining IDs is large enough. This is safe pruning because no valid answer can extend the partial team."},
	"heap":           {"A full min-heap stores the three highest scores [6, 9, 8]. A 7 arrives. Which score is discarded?", []string{"6", "7", "9"}, 0, "The smallest retained score is the current cutoff. The new value beats it, so 7, 8 and 9 remain."},
	"monotone-stack": {"For prices [5, 5, 6], what waits should the two equal prices receive?", []string{"[1, 1]", "[2, 1]", "[0, 1]"}, 1, "An equal price resolves neither wait. Both indices stay pending until the 6 arrives."},
	"linear-dp":      {"For rewards [4, 6, 4], why can taking the single largest payoff fail?", []string{"The first and last days are adjacent", "Negative rewards are compulsory", "The nonadjacent outer days total 8"}, 2, "Compare skipping the middle day and taking both outer days with taking the middle day alone. The local maximum loses."},
	"greedy":         {"The farthest reachable index is 3. Index 4 offers a jump of length 20. Can it extend your reach?", []string{"No, you cannot reach that index", "Yes, every jump contributes", "Only if index 5 is empty"}, 0, "A jump helps only if you can stand on its starting platform. Reaching a gap ends the scan."},
	"topology":       {"Tasks 0 and 1 both precede task 2. Task 3 depends on task 2. With unlimited workers, how many rounds are required?", []string{"2", "3", "4"}, 1, "Run 0 and 1 together in round one, then 2 in round two and 3 in round three."},
	"prefix-count":   {"How many nonempty zero-sum ranges are in [0, 0]?", []string{"1", "2", "3"}, 2, "The two singletons and the full pair all qualify. Repeated prefix sums each represent a different start."},
	"answer-search":  {"A capacity of 12 is feasible. What does this tell you about 13?", []string{"It is also feasible", "It always takes fewer trips", "It must be the minimum"}, 0, "The exact same groups fit with more capacity. That single direction of change makes binary search possible."},
	"union-find":     {"A link joins two members already in the same component. What happens to the component count?", []string{"It decreases by one", "It stays the same", "It increases by one"}, 1, "Only a union of different roots reduces the number of disjoint components. Extra internal edges leave the partition unchanged."},
	"weighted-path":  {"Routes cost 0 → 1 = 9, 0 → 2 = 2, 2 → 1 = 3. When should the cost to 1 become final?", []string{"When 1 is first discovered at cost 9", "Before visiting stop 0", "When 1 is selected at cost 5"}, 2, "The route through 2 improves the initial estimate. With nonnegative edges the smallest unsettled distance is safe to finalize."},
	"trie":           {"Words are ['art', 'arm', 'art']. How many matches should the prefix 'ar' report?", []string{"3", "2", "0"}, 0, "The path through a and r receives a visit for each inserted word, including duplicates. A terminal marker alone would miss longer words."},
	"deque":          {"A 9 arrives behind a 6 in the current window. Why may the 6 be removed from the back?", []string{"It is already outside the window", "The 9 is larger and expires later", "The 6 will be needed in the next window"}, 1, "Every future window that still contains the 6 also contains this newer 9. The 6 cannot be the maximum."},
	"edit-distance":  {"What does the base cell for changing an empty string into a prefix of length j contain?", []string{"0", "1", "j"}, 2, "Exactly j insertions are necessary and sufficient. This initializes the entire first row."},
	"lis":            {"In the strictly increasing subsequence algorithm, where does another 5 go when tails = [1, 5, 8]?", []string{"Replace the 5", "After the 8", "Replace the 8"}, 0, "Use the first tail greater than or equal to 5. An equal number cannot extend a strictly increasing subsequence."},
	"bitmask":        {"The assignment mask is binary 1011. Who should receive a job next with zero-based worker indices?", []string{"Worker 2", "Worker 3", "Worker 11"}, 1, "Three set bits mean three jobs have been assigned to workers 0, 1 and 2. The count of set bits gives the next worker."},
	"interval-dp":    {"When the final merge splits a range into two adjacent groups, what extra cost must be added to the two subproblem costs?", []string{"The smaller group’s sum", "The distance between the groups", "The sum of all piles in the range"}, 2, "Each side has become a single pile. Their combined size is the original range sum, independent of the split."},
}

// On repeat visits, trade the first demonstration for an unseen check.
// Keep the number of cases stable so past result counts stay comparable.
var variations = map[string][2]Case{
	"running-total":  {{"[[5,-9,4,-3,1]]", "-4", "Recover without setting a new low"}, {"[[-3,5,-2,-4,-1,6]]", "-5", "The low comes before the last recovery"}},
	"frequency":      {{`["cdbdddac"]`, "2", "Check the counts before choosing"}, {`["cacbbbad"]`, "7", "Rare label at the very end"}},
	"two-pointers":   {{"[[-6,-2,-2,-1,1,2,2],-6]", "false", "No partner despite duplicates"}, {"[[-8,-5,-3,4,6],-8]", "true", "Two negative weights"}},
	"prefix":         {{"[[4,-3,4,3,-4,2],[[2,4],[1,5],[0,4]]]", "[7,0,8]", "Overlapping ranges including a zero sum"}, {"[[-2,5],[[0,2],[0,2],[1,1]]]", "[3,3,0]", "Repeat a query before an empty range"}},
	"fixed-window":   {{"[[-6,3,0,4],4]", "1", "The window covers every element"}, {"[[-8,-1,-1,-5,-2],2]", "-2", "Best loss in the middle"}},
	"stack":          {{`["AABbaBba"]`, "true", "Siblings in one block"}, {`["AaBBb"]`, "false", "Open block after a complete pair"}},
	"lower-bound":    {{"[[-6,-5,-4,0,0,3,4],1]", "5", "First value after a plateau"}, {"[[-5,-2,1,2,2,2,2,3,5],2]", "3", "A long run of target values"}},
	"merge":          {{"[[-6,-4,-4,0],[-6,-4,0,1,5]]", "[-6,-6,-4,-4,-4,0,0,1,5]", "Duplicates in both inputs"}, {"[[-2,2,5],[-6,-5,-4,-3,3,4]]", "[-6,-5,-4,-3,-2,2,3,4,5]", "Multiple early elements from the right"}},
	"linked-cycle":   {{"[[4,6,3,7,3,8,7,7,6]]", "true", "A long path into a self-loop"}, {"[[2,0,3,-1]]", "false", "A path skipping a backward link"}},
	"tree-depth":     {{"[[2,[],[-1,[],[4,[],[-1,[],[]]]]]]", "4", "A chain of right children"}, {"[[1,[2,[3,[],[]],[]],[2,[],[3,[4,[],[]],[]]]]]", "4", "Repeated node values on different branches"}},
	"unique-window":  {{`["bdabcdab"]`, "4", "A repeating block"}, {`["dacacd"]`, "3", "A repeat outside the current window"}},
	"intervals":      {{"[[[7,12],[8,12],[3,14],[6,8],[0,6],[3,9],[2,8]]]", "14", "Many nested shifts"}, {"[[[6,6],[3,5],[1,3],[8,9]]]", "5", "Empty shift inside a gap"}},
	"breadth-first":  {{"[[3,[],[-2,[-2,[0,[],[]],[-2,[],[]]],[4,[],[-3,[],[]]]]]]", "[3,-2,2,-5]", "Negative values at different depths"}, {"[[4,[2,[],[5,[],[]]],[-2,[],[]]]]", "[4,0,5]", "A zero sum still counts as a level"}},
	"flood-fill":     {{"[[[0,0,1],[0,0,1],[1,1,1],[1,1,0]]]", "7", "A narrow bridge into a block"}, {"[[[1,1,0,1,1]]]", "2", "Tied regions in a single row"}},
	"backtracking":   {{"[5,4]", "[[1,2,3,4],[1,2,3,5],[1,2,4,5],[1,3,4,5],[2,3,4,5]]", "Omit exactly one ID"}, {"[5,1]", "[[1],[2],[3],[4],[5]]", "A team for each ID"}},
	"heap":           {{"[[-2,-2,1,1,1,-6,3,1],7]", "-2", "Equal scores around the cutoff"}, {"[[7,7,2,9,10,7],3]", "7", "Late changes to the heap"}},
	"monotone-stack": {{"[[-5,-6,5,-3,2,5,-5,1,1]]", "[2,1,0,1,1,0,1,0,0]", "Repeated highs do not resolve a wait"}, {"[[3,3,2,2,6]]", "[4,3,2,1,0]", "One late peak resolves the whole stack"}},
	"linear-dp":      {{"[[-2,0,-3,3,3]]", "3", "Equal choices on adjacent days"}, {"[[6,10,6,-3,4]]", "16", "Take both neighbors and skip a loss"}},
	"greedy":         {{"[[1,3,2,1,3,0,0,0,2]]", "false", "The last move falls one step short"}, {"[[2,4,0,0,0,1]]", "true", "A short first jump opens a longer route"}},
	"topology":       {{"[5,[[0,1],[2,1],[1,4],[3,4]]]", "3", "Merge two dependency chains"}, {"[4,[[0,1],[2,3],[3,2]]]", "-1", "A cycle outside the first component"}},
	"prefix-count":   {{"[[-1,6,5,0,4,2,3],4]", "2", "Zero permits two starting points"}, {"[[1,-1,1,-1,1],1]", "6", "Many overlapping paths to one"}},
	"answer-search":  {{"[[3,5,6,11],2]", "14", "The average load is infeasible"}, {"[[3,3,10,10,9],2]", "19", "Only one split achieves the minimum"}},
	"union-find":     {{"[6,[[0,2],[2,0],[2,2],[4,4]]]", "[5,5,5,5]", "Reverse links and self-links"}, {"[5,[[2,1],[0,4],[4,1],[2,0],[3,1]]]", "[4,3,2,2,1]", "Reconnect two members of a merged team"}},
	"weighted-path":  {{"[3,[[2,0,5],[0,1,4],[0,0,7],[1,1,0],[2,2,1],[2,0,5],[1,1,3]]]", "[0,4,-1]", "Incoming routes cannot be taken backward"}, {"[4,[[0,1,5],[0,2,1],[2,1,0],[1,3,2],[0,3,9]]]", "[0,1,1,3]", "A free leg improves two routes"}},
	"trie":           {{`[["aaa","a","","aba",""],["","aa","b","aa"]]`, "[5,1,0,1]", "Empty words and a repeated query"}, {`[["aa","aaa","","bba","ba"],["b","a","","ab"]]`, "[2,2,5,0]", "A missing branch after a shared letter"}},
	"deque":          {{"[[-2,4,-6,3,2],3]", "[4,4,3]", "An old maximum expires"}, {"[[3,1,3,2,2,1],2]", "[3,3,3,2,2]", "Ties cross window boundaries"}},
	"edit-distance":  {{`["ba","dad"]`, "2", "Combine replacement and insertion"}, {`["abcd","acbd"]`, "2", "Swapping neighbors is not a single edit"}},
	"lis":            {{"[[3,-2,-6,1,1,3,-6,-2]]", "3", "Equal tails between two low values"}, {"[[-5,-1,-1,-2,4,3,-4]]", "3", "A late small value improves a short tail"}},
	"bitmask":        {{"[[[1,6,9],[9,7,14],[1,3,10]]]", "17", "Competing cheap assignments"}, {"[[[1,12,6],[1,4,3],[12,7,9]]]", "11", "Save the middle job for the last worker"}},
	"interval-dp":    {{"[[6,1,2,6,2,6,2]]", "69", "Choose among several final splits"}, {"[[2,2,1,2]]", "14", "Equal end piles"}},
}
