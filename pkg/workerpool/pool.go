package workerpool

import (
	"context"
	"errors"
	"sync"
)

var (
	ErrWorkerPoolClosed = errors.New("worker pool is closed")
)

type WorkerPool[T any] struct {
	jobs    chan T
	wg      sync.WaitGroup
	handler func(input T)
	ctx     context.Context
	cancel  context.CancelFunc
}

func New[T any](workerCount int, handler func(task T)) *WorkerPool[T] {

	ctx, cancel := context.WithCancel(context.Background())

	p := &WorkerPool[T]{
		jobs:    make(chan T, workerCount),
		handler: handler,
		ctx:     ctx,
		cancel:  cancel,
	}

	p.wg.Add(workerCount)
	for range workerCount {
		go func() {
			defer p.wg.Done()
			for {
				select {
				case job := <-p.jobs:
					p.handler(job)
				case <-p.ctx.Done():
					return
				}
			}
		}()
	}

	return p
}

func (p *WorkerPool[T]) Submit(job T) error {
	select {
	case p.jobs <- job:
		return nil
	case <-p.ctx.Done():
		return ErrWorkerPoolClosed
	}
}

func (p *WorkerPool[T]) Wait() chan struct{} {
	done := make(chan struct{})
	go func() {
		p.wg.Wait()
		close(done)
	}()
	return done
}

func (p *WorkerPool[T]) Close() {
	p.cancel()
	p.wg.Wait()
	close(p.jobs)
}
