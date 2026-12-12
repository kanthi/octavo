# Concurrency

Goroutines and channels make concurrent pipelines straightforward in Go.

```go
ch := make(chan string, 1)
ch <- "hello from octavo"
fmt.Println(<-ch)
```
