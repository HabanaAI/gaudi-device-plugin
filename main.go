// Copyright (C) 2025 Intel Corporation

// This program is free software; you can redistribute it and/or modify it
// under the terms of the GNU General Public License version 2 or later, as published
// by the Free Software Foundation.

// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
// GNU General Public License for more details.

// You should have received a copy of the GNU General Public License
// along with this program; if not, see <http://www.gnu.org/licenses/>.

// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"syscall"

	"github.com/fsnotify/fsnotify"

	hlml "github.com/HabanaAI/gohlml"
	pluginapi "k8s.io/kubelet/pkg/apis/deviceplugin/v1beta1"
)

// build is overridden with an actual version in the build process.
var build = "develop"

// Use CDI to allocate devices, environment variables, runtime hook etc.
var useCdi = flag.Bool("cdi", false, "use CDI devices to allocate devices")
var habanaHookPath = flag.String("habana-hook-path", "/usr/bin/habana-container-hook", "path to the habana-container-hook")

func main() {
	log := initLogger()

	flag.Parse()

	if err := run(log); err != nil {
		log.Error(err.Error())
		os.Exit(1)
	}
}

func initLogger() *slog.Logger {
	lvl := slog.LevelInfo
	if os.Getenv("LOG_LEVEL") == slog.LevelDebug.String() {
		lvl = slog.LevelDebug
	}
	attrs := []slog.Attr{
		slog.String("service", "habana-device-plugin"),
	}
	h := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lvl}).WithAttrs(attrs)
	return slog.New(h)
}

func run(log *slog.Logger) error {
	restart := true
	log.Info("Started Habana device plugin manager", "version", build)

	log.Info("Initializing HLML...")
	if err := hlml.Initialize(); err != nil {
		return fmt.Errorf("failed to initialize HLML: %w", err)
	}
	defer func() {
		log.Info("Shutting down hlml")
		err := hlml.Shutdown()
		if err != nil {
			log.Error(err.Error())
		}
	}()

	log.Info("Starting FS watcher...")
	watcher, err := newFSWatcher(pluginapi.DevicePluginPath)
	if err != nil {
		return fmt.Errorf("failed to create FS watcher: %w", err)
	}
	defer watcher.Close()

	log.Info("Starting OS watcher...")
	sigs := newOSWatcher(syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT)

	dev, err := hlml.GetDeviceTypeName()
	if err != nil {
		return fmt.Errorf("failed detecting Habana's devices on the system: %w", err)
	}

	devicePlugin := NewHabanalabsDevicePlugin(
		log,
		NewDeviceManager(log, strings.ToUpper(dev)),
		"habana.ai/"+dev,
		pluginapi.DevicePluginPath+dev+"_habanalabs.sock",
		*useCdi,
		*habanaHookPath,
	)

L:
	for {
		if restart {
			err = devicePlugin.Stop()
			if err != nil {
				log.Warn("Failed stopping device plugin gracefully", "error", err)
			}

			numDevices, err := hlml.DeviceCount()
			if err != nil {
				return fmt.Errorf("failed getting number of devices: %w", err)
			}

			if numDevices == 0 {
				continue
			}

			if err := devicePlugin.Serve(); err != nil {
				log.Error(err.Error())
				return fmt.Errorf("could not contact Kubelet, retrying. Did you enable the device plugin feature gate?")
			}
			restart = false
		}

		select {
		case event := <-watcher.Events:
			if event.Name == pluginapi.KubeletSocket && event.Op&fsnotify.Create == fsnotify.Create {
				log.Warn("Kubelet restart detected, restarting device plugin.")
				restart = true
			}
		case err := <-watcher.Errors:
			log.Error("Watcher error received", "error", err)
		case s := <-sigs:
			switch s {
			case syscall.SIGHUP:
				log.Info("Received SIGHUP, restarting.")
				restart = true
			default:
				log.Info("Received OS signal. Shutting down", "signal", s)
				if err := devicePlugin.Stop(); err != nil {
					log.Error("Failed stopping device plugin gracefully", "error", err)
				}
				break L
			}
		}
	}
	return nil
}
