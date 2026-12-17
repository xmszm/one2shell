package journal

import (
	"context"
	"io"
	"os/exec"
	"sync"
)

// 每块最多 4 KiB。string 只用来保存不可变的原始字节，不按字符或行切割。
const ChunkSize = 4096

type Event struct {
	Seq    uint64
	Stream string
	Data   string
}

// 每个观察者只记录自己的下一个序号。没有每人一份的队列，也不用等待慢窗口。
type Journal struct {
	mu      sync.Mutex
	ring    []Event
	next    uint64
	changed chan struct{}
	done    bool
}

func New(slots int) *Journal {
	return &Journal{ring: make([]Event, slots), changed: make(chan struct{})}
}

func (j *Journal) Append(stream string, p []byte) {
	for len(p) > 0 {
		n := min(len(p), ChunkSize)
		data := string(p[:n])
		p = p[n:]
		j.mu.Lock()
		j.ring[j.next%uint64(len(j.ring))] = Event{j.next, stream, data}
		j.next++
		close(j.changed)
		j.changed = make(chan struct{})
		j.mu.Unlock()
	}
}

// 只在所有输出写入器退出后调用一次。
func (j *Journal) Finish() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.done = true
	close(j.changed)
}

// 若返回的 Seq 大于请求序号，较早的块已经被覆盖。取消只影响这次读取。
func (j *Journal) Read(ctx context.Context, seq uint64) (Event, error) {
	for {
		if err := ctx.Err(); err != nil {
			return Event{}, err
		}
		j.mu.Lock()
		if seq < j.next {
			size := uint64(len(j.ring))
			if j.next-seq > size {
				seq = j.next - size
			}
			e := j.ring[seq%size]
			j.mu.Unlock()
			return e, nil
		}
		changed, done := j.changed, j.done
		j.mu.Unlock()
		if done {
			return Event{}, io.EOF
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return Event{}, ctx.Err()
		}
	}
}

func (j *Journal) Writer(stream string, dest io.Writer) io.Writer { return relay{stream, dest, j} }

type relay struct {
	name    string
	caller  io.Writer
	history *Journal
}

func (r relay) Write(p []byte) (int, error) {
	// 调用者是主通道，允许反压；观察者只能读历史，不能卡住转发。
	n, err := r.caller.Write(p)
	if n > 0 {
		r.history.Append(r.name, p[:n])
	}
	if n < len(p) && err == nil {
		err = io.ErrShortWrite
	}
	return n, err
}

// os/exec 用两个独立的复制循环排空 stdout 和 stderr。Run 等它们都结束才返回。
// out 和 errOut 应为独立 writer，或自行保证并发安全。
func RunPipe(cmd *exec.Cmd, out, errOut io.Writer, history *Journal) error {
	defer history.Finish()
	cmd.Stdout = relay{"stdout", out, history}
	cmd.Stderr = relay{"stderr", errOut, history}
	return cmd.Run()
}
