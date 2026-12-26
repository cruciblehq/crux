package agent

// Writer that sends each write as output on one stream of an execution response.
type streamWriter struct {
	out    *ExecWriter // Writer of the execution response the output messages go to.
	stream Stream      // Stream the output messages are tagged with.
}

// Sends p as output on the writer's stream.
func (w *streamWriter) Write(p []byte) (int, error) {
	if err := w.out.Output(w.stream, p); err != nil {
		return 0, err
	}
	return len(p), nil
}
