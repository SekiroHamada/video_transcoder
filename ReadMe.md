# Start the consumer

First start the rabbitmq, then do this in the vscode terminal
```bash
$env:RABBITMQ_URL="amqp://cpp_consumer:consumer_secret@localhost:5672/"
go run ./cmd/worker
```

