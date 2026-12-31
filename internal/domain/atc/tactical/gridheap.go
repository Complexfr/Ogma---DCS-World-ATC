package tactical

type gridHeap []gridNode

func (h gridHeap) Len() int { return len(h) }

func (h gridHeap) Less(i, j int) bool { return h[i].cost < h[j].cost }

func (h gridHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }

func (h *gridHeap) Push(x any) { *h = append(*h, x.(gridNode)) }

func (h *gridHeap) Pop() any { o := *h; x := o[len(o)-1]; *h = o[:len(o)-1]; return x }
