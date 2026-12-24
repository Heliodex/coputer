package main

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/Heliodex/coputer/bundle"
	"github.com/Heliodex/coputer/wallflower/client"
	"github.com/Heliodex/coputer/wallflower/net"
	"github.com/syncthing/notify"
)

func changed(n *net.Node, path, name string) {
	// fmt.Println("Updating program  ", path)
	b, err := bundle.Bundle(path)
	if err != nil {
		fmt.Println("Failed to bundle dev program:", err)
		return
	}

	if _, err = client.Execution.StoreProgram(n.Pk, name, b); err != nil {
		fmt.Println("Failed to store dev program:", err)
	}
}

func watchPath(n *net.Node, path string) {
	fmt.Printf("Watching path %s for changes...\n", path)

	name := programName(path)

	fmt.Printf("Your program will be served on your gateway as http://%s-%s.localhost:2517\n", name, n.Pk.EncodeNoPrefix())

	// "..." watches the directories inside the path too.
	// Make the channel buffered to ensure no event is dropped. Notify will drop
	// an event if the receiver is not able to keep up the sending pace.
	c := make(chan notify.EventInfo, 1)

	if err := notify.Watch(filepath.Join(path, "..."), c, notify.All); err != nil {
		fmt.Printf("Failed to watch path %s: %v\n", path, err)
		return
	}

	defer notify.Stop(c)

	// only after starting to watch, so no change is missed in between
	changed(n, path, name)

	// Batch events: call changed() only if no new events arrive within 100ms
	var batched <-chan time.Time // blocks forever while nil

	for {
		select {
		case <-c:
			// fmt.Printf("Change detected in %s: %s\n", path, event.Event())
			batched = time.After(100 * time.Millisecond)
		case <-batched:
			changed(n, path, name)

			batched = nil
		}
	}
}
