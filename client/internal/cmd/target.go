package cmd

import (
	"context"
	"fmt"
	"strings"

	"github.com/shellhub-io/shellhub/client/internal/session"
)

const namespaceEnv = "SHELLHUB_NAMESPACE"

type environment struct {
	namespace string
	authSock  string
	term      string
}

type environmentKey struct{}

func withEnvironment(ctx context.Context, read environment) context.Context {
	return context.WithValue(ctx, environmentKey{}, read)
}

func environmentOf(ctx context.Context) environment {
	read, _ := ctx.Value(environmentKey{}).(environment)

	return read
}

func readEnvironment(lookup func(string) (string, bool)) environment {
	namespace, _ := lookup(namespaceEnv)
	authSock, _ := lookup("SSH_AUTH_SOCK")
	term, _ := lookup("TERM")

	return environment{namespace: namespace, authSock: authSock, term: term}
}

type namespaceSource string

const (
	sourceFlag  namespaceSource = "flag"
	sourceEnv   namespaceSource = "env " + namespaceEnv
	sourceSaved namespaceSource = "saved"
	sourceOnly  namespaceSource = "only namespace"
)

type target struct {
	Namespace *session.Namespace
	Device    string
	Source    namespaceSource
}

func (t target) Name() string { return t.Namespace.Name + "." + t.Device }

func currentNamespace(ctx context.Context, s *session.Session, flag string) (*session.Namespace, namespaceSource, error) {
	env := environmentOf(ctx)

	if flag != "" {
		ns, err := s.Namespace(flag)

		return ns, sourceFlag, err
	}

	if env.namespace != "" {
		ns, err := s.Namespace(env.namespace)

		return ns, sourceEnv, err
	}

	if s.DefaultNamespace != "" {
		if ns, err := s.Namespace(s.DefaultNamespace); err == nil {
			return ns, sourceSaved, nil
		}
	}

	if ns, ok := s.Only(); ok {
		return ns, sourceOnly, nil
	}

	return nil, "", fmt.Errorf("name the namespace with -n, %s or `shellhub namespace use`; the CLI reaches %s",
		namespaceEnv, strings.Join(s.Names(), ", "))
}

func resolveTarget(ctx context.Context, s *session.Session, device, flag string) (target, error) {
	device = strings.TrimSuffix(strings.ToLower(device), hostSuffix)

	if name, rest, found := strings.Cut(device, "."); found {
		if flag != "" && flag != name {
			return target{}, fmt.Errorf("%s names namespace %s, but -n names %s", device, name, flag)
		}

		ns, err := s.Namespace(name)
		if err != nil {
			return target{}, err
		}

		return target{Namespace: ns, Device: rest, Source: ""}, nil
	}

	ns, source, err := currentNamespace(ctx, s, flag)
	if err != nil {
		return target{}, fmt.Errorf("%s: %w", device, err)
	}

	return target{Namespace: ns, Device: device, Source: source}, nil
}
