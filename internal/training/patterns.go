package training

// Pattern gives the learner an unfamiliar scenario before revealing its
// connection to a lesson. Recognition has no effect on recall scores.
func Pattern(id string) Check {
	if q, ok := drills[id]; ok {
		return q
	}
	return patterns[id]
}

var patterns = map[string]Check{
	"running-total": {
		"A turnstile reports a stream of arrivals and exits. Which approach gives the peak occupancy in one pass with two numbers?",
		[]string{"Sort events by group size", "Update the current count and its highest value", "Keep only the largest group that entered"},
		1,
		"An occupancy is the sum of all changes so far. Start at the initial occupancy, then compare each running count with the peak. Sorting loses the order, and several small groups may be present together.",
	},
	"frequency": {
		"Two long, unsorted lists of product IDs should contain identical quantities of each ID. Which check takes expected linear time and preserves duplicates?",
		[]string{"Add one per ID in the first list, subtract one per ID in the second and check all counts", "Compare the two sets of IDs", "Sort both lists and compare them element by element"},
		0,
		"A hash map tracks multiplicity in expected constant time per item. A set makes [A, A, B] look like [A, B, B]. Comparison sorting works but costs more than linear time.",
	},
	"two-pointers": {
		"A sorted list of prices is already in memory. Can two distinct items use exactly the budget? You have linear time and constant extra space.",
		[]string{"Store all earlier prices in a set", "Try every pair until one works", "Compare the cheapest and dearest remaining items and move one end inward"},
		2,
		"If the sum is too small, even the most expensive partner fails for the left item. The symmetric argument removes the right item when the sum is too large. A set uses linear space and all pairs can take quadratic time.",
	},
	"prefix": {
		"A read-only sequence of hourly readings must answer a million totals for arbitrary start and end times. Which preparation makes each query constant time?",
		[]string{"Store cumulative totals at all boundaries", "Sort readings by size and store their ranks", "Slide a window with one fixed length"},
		0,
		"For [a, b), subtract the total before a from the total before b. Build these totals once in linear time. The queries have different lengths and depend on the original positions.",
	},
	"fixed-window": {
		"Find the highest average over exactly 30 consecutive days in an unsorted year of temperatures. What should the next day change?",
		[]string{"Restart the interval whenever a reading is negative", "Add the entering reading and subtract the one that leaves", "Keep the 30 largest temperatures seen so far"},
		1,
		"All valid windows have the same denominator. Maintain the sum and compare it with the best full window. Removing arbitrary negative days changes the length, and picking isolated days breaks continuity.",
	},
	"stack": {
		"You are checking a sequence of nested function calls. A return must match the latest call that has not returned yet. Which structure fits?",
		[]string{"A queue of outstanding calls", "A count of each function name", "A stack of outstanding calls"},
		2,
		"The most recent open call must close first. Counts lose the nesting order and a queue would close the oldest call first. Try the stream call A, call B, return A.",
	},
	"lower-bound": {
		"A sorted log repeats some timestamps. You need the index of the first event at or after a cutoff, even when the cutoff is absent. Aim for logarithmic time.",
		[]string{"Search for any timestamp equal to the cutoff", "Binary search for the first index where time is at least the cutoff", "Scan from the start until the cutoff is reached"},
		1,
		"The condition changes from false to true at one boundary. Keep that boundary in the search interval, moving left even on equality. An exact match can land in the middle of duplicates and a scan can visit the whole log.",
	},
	"merge": {
		"Two independent logs are already ordered by time. Produce one ordered stream in linear time without keeping a full copy in memory.",
		[]string{"Emit the earlier of the two current records, then advance only that stream", "Concatenate the streams in arrival order", "Load all records and sort them together"},
		0,
		"Each head is the smallest pending item of its own stream. The smaller head is therefore next overall. Drain the other stream when one ends. Concatenation can interleave timestamps incorrectly and sorting stores the whole input.",
	},
	"linked-cycle": {
		"Each screen of a menu has one possible next screen or exits. From the start, detect an endless loop using constant extra space, without changing the links.",
		[]string{"Check whether any screen points directly to itself", "Keep a set of every visited screen", "Advance two cursors by one and two links and check for a meeting"},
		2,
		"Inside a cycle, the faster cursor gains one position per round until they meet. An exit ends the search. Self-links miss longer loops and a visited set grows with the path.",
	},
	"tree-depth": {
		"A folder tree has no shared subfolders. You need the largest number of folders on a root-to-leaf path. What should each nonempty subtree return?",
		[]string{"One plus the sum of its children's results", "One plus the greatest child depth, treating missing children as zero", "The number of immediate child folders"},
		1,
		"A path continues into a single child. Choose the deepest child and include the current folder. A leaf has depth one. Adding all child sizes counts folders on different branches.",
	},
	"unique-window": {
		"In a stream of event IDs, find the longest consecutive run with no repeated ID. The length is unknown. What can you maintain in one pass?",
		[]string{"A fixed window of the last ten events", "The total frequency of each ID in the stream", "A left boundary and the last position of each ID"},
		2,
		"When a repeat is inside the current window, advance the left boundary past that occurrence. Never move it backward. A fixed length cannot explore all lengths, and overall counts lose where a repeat happened.",
	},
	"intervals": {
		"A machine has overlapping maintenance bookings with arbitrary endpoints. How do you find the total time it will be unavailable?",
		[]string{"Sort by start, extend the current end on overlap and total disjoint spans", "Add all booking durations together", "Subtract the earliest start from the latest end"},
		0,
		"Sorting makes it safe to finish a span once the next booking starts after its end. Summing each booking double counts overlaps and using the outer endpoints counts gaps as well.",
	},
	"breadth-first": {
		"Every move between neighboring stations takes one minute. Which search guarantees the first visit to the destination uses the fewest moves?",
		[]string{"Go as deep as possible along the first branch", "Use a queue and visit unseen stations in distance order", "Always take the station geographically closest to the goal"},
		1,
		"Breadth-first search finishes the current distance layer before entering the next. Mark stations when enqueuing them. Depth-first traversal and geography can both favor a long detour.",
	},
	"flood-fill": {
		"You click a colored pixel. Only matching pixels reachable through up, down, left and right moves should change. Which strategy works even for irregular shapes?",
		[]string{"Replace every pixel of that color in the image", "Paint the smallest rectangle covering matching pixels", "Explore matching neighbors from the click and mark each pixel once"},
		2,
		"The defining property is connectivity to the click. Use a stack or queue, marking a pixel when discovered. The same color may occur in disconnected patches, and a rectangle may include holes.",
	},
	"backtracking": {
		"List every valid seating order for eight distinct guests. Some pairs cannot sit next to each other. How can you skip whole groups of invalid orders?",
		[]string{"Extend one seat at a time, reject conflicts immediately and undo choices on return", "Choose a valid next guest greedily and never reconsider", "List all complete orders before checking neighbors"},
		0,
		"An invalid pair in the fixed prefix remains invalid after any extension. Backtracking prunes that whole branch. Greedy choice can miss valid orders and checking only at the end wastes work on impossible prefixes.",
	},
	"heap": {
		"A stream contains millions of scores. After each arrival report the tenth highest score so far, counting ties separately. You can store only ten scores.",
		[]string{"Use a max-heap of ten and remove the maximum when full", "Use a min-heap of the ten largest scores and read its root once full", "Keep only the highest score and the number of records"},
		1,
		"The smallest of the ten retained values is the cutoff. Once full, replace the root only when a higher score arrives. Removing the maximum discards a winner, and one maximum cannot capture the tenth score.",
	},
	"monotone-stack": {
		"For every day, find how long until the next strictly lower price. Which method resolves all waiting days in linear time?",
		[]string{"Restart a scan from every day", "Store waiting days in a queue and inspect only the oldest", "Keep unresolved indices on a stack and pop prices above today's price"},
		2,
		"A lower price resolves consecutive larger prices at the top. Each day enters and leaves the stack at most once. A low price at the front of a queue can block later high prices, and repeated scans can be quadratic.",
	},
	"linear-dp": {
		"Each row of a garden has a harvest value. Harvesting neighboring rows is forbidden. Which approach maximizes value along the full line?",
		[]string{"Take the highest remaining value and discard both neighbors", "At each row compare skipping it with taking it plus the best value two rows back", "Always choose the larger total of odd and even rows"},
		1,
		"The best prefix either includes its final row or skips it. Consider [5, 6, 5] to see greedy selection fail. In [5, 1, 1, 5], the optimum uses both parities.",
	},
	"greedy": {
		"You can move forward by any positive number of steps up to the number on your current tile. Can you reach the last tile? Which one-pass summary is sufficient?",
		[]string{"The farthest index reachable using the tiles already scanned", "The largest number printed anywhere on the board", "The position reached by always taking the longest jump"},
		0,
		"All positions up to the current frontier are reachable because shorter jumps are allowed. Extend that frontier only from reachable tiles. A large number past a gap is useless, and jumping straight to the frontier can skip a better launch point.",
	},
	"topology": {
		"Tasks take one day each, run in parallel and have prerequisite lists. How can you compute the minimum number of days and detect impossible plans?",
		[]string{"Order tasks by their number of prerequisites once", "Start a depth-first walk and use its first completed chain", "Process all currently unblocked tasks together, then remove their outgoing dependencies"},
		2,
		"Each wave is one day. Newly unblocked tasks enter the next wave. Leftover tasks after the queue empties indicate a dependency cycle. An initial count or a single chain misses dependencies revealed later.",
	},
	"prefix-count": {
		"A ledger contains credits and debits. How can you count every consecutive span totaling exactly 20 in expected linear time?",
		[]string{"Shrink a window whenever its total exceeds 20", "Count earlier running totals equal to the current total minus 20", "Keep a set of all distinct running totals"},
		1,
		"A span total is the difference of two prefixes. Count all matching earlier boundaries, starting with one zero. Debits can lower a running total, so shrinking early loses valid spans. A set loses repeated boundaries.",
	},
	"answer-search": {
		"A machine runs at a positive integer speed. You can cheaply simulate whether it finishes by noon. Faster speeds never turn a success into a failure. How can you find the slowest feasible speed in logarithmically many simulations within a known feasible upper bound?",
		[]string{"Binary search the speed range using the simulation as a feasibility check", "Try every speed from one upward", "Divide total work by the time budget and round once"},
		0,
		"The predicate changes from false to true at one threshold. Keep the feasible half-boundary when a speed works and discard all slower speeds when it fails. Scanning is linear in the range and an average ignores rounding or other scheduling rules.",
	},
	"union-find": {
		"Roads are added one at a time between towns. After every addition, report the number of connected groups. Which approach efficiently handles duplicates and cycles?",
		[]string{"Decrease the group count for every road", "Run a full graph traversal after every insertion", "Maintain disjoint sets and decrement only when two distinct roots join"},
		2,
		"An added edge either joins two components or stays within one. A union of different roots distinguishes these cases. Counting every road fails on repeated connections, and repeated traversal visits the same roads many times.",
	},
	"weighted-path": {
		"All routes have nonnegative tolls of varying sizes. You need the cheapest total toll from one city to every other reachable city. Which rule lets you finalize the next city?",
		[]string{"Finalize the first time a neighbor is discovered", "Choose the unsettled city with the smallest tentative total", "Take the cheapest outgoing edge from the current city"},
		1,
		"Dijkstra's algorithm compares entire path costs. With nonnegative edges, going through another unsettled city cannot improve the current minimum. A first visit may be expensive, and the cheapest single edge can lead to a costly detour.",
	},
	"trie": {
		"A dictionary grows while people type. You need a count of words starting with each typed prefix in time proportional to the prefix length. Which index fits?",
		[]string{"A tree of characters with a count at each node", "A set of complete words with no prefix entries", "A map from the first letter to an unsorted list of words"},
		0,
		"Follow the prefix one character at a time. Each node counts insertions through it. Complete-word lookup does not answer a partial match, and a first-letter bucket may contain the entire dictionary.",
	},
	"deque": {
		"For every consecutive block of k sensor readings, report its maximum. The window slides by one reading. How can all maxima be found in linear time?",
		[]string{"Use only the last maximum value and forget its position", "Recompute the maximum from scratch when it expires", "Keep candidate indices in a decreasing deque and expire old indices at the front"},
		2,
		"A newer reading at least as large as an older candidate dominates it for the rest of that candidate's lifetime. Remove dominated indices at the back. A lone maximum loses the runner-up and repeated rescans are costly on a decreasing sequence.",
	},
	"edit-distance": {
		"You may insert, delete or replace one character at a time. How do you find the fewest edits needed to turn one label into another?",
		[]string{"Count only mismatched positions in the two labels", "Tabulate the optimum for every pair of prefix lengths", "Compare the frequency of each letter and ignore its position"},
		1,
		"A final insertion, deletion or substitution moves between neighboring prefix states. A matching pair uses the diagonal for free. Position-by-position comparisons miss shifts and equal letter counts do not guarantee equal order.",
	},
	"lis": {
		"You can skip observations while preserving order. Find the length of the longest strictly increasing selection in O(n log n) time. What do you track?",
		[]string{"The smallest possible final value for each length, updated by lower bound", "The longest uninterrupted increasing run", "A growing list that accepts only values above the last accepted one"},
		0,
		"A smaller tail of the same length gives future items more options. Replace the first tail at least as large as the new value. Consecutive runs cannot skip items, and committing to an early large value fails on [9, 1, 2, 3].",
	},
	"bitmask": {
		"Twelve jobs must be given to twelve workers, one each, at minimum total cost. The next worker is fixed by how many jobs are taken. Which state avoids recomputing equivalent partial assignments?",
		[]string{"The number of assigned jobs alone", "The identity of the last job given out", "A mask of the used jobs with the lowest total cost to reach it"},
		2,
		"The unused jobs and the next worker determine every legal continuation. A mask supplies both, since its set bits count assigned jobs. A count alone or the most recent job loses which jobs remain available.",
	},
	"interval-dp": {
		"You can merge only adjacent piles, paying their combined size each time. Which decomposition considers every possible final merge while preserving order?",
		[]string{"Merge the two smallest piles anywhere each time", "For each interval, try every split between its left and right final pieces", "Always combine the cheapest neighboring pair first"},
		1,
		"The last merge joins two contiguous subintervals. Add their optimal costs and the entire interval sum, then minimize over splits. Arbitrary pairs can violate adjacency. On [4, 3, 3, 4], taking the middle pair first costs 30 while the two outer pairs give 28.",
	},
}
