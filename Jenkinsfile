pipeline {
  agent any

  options {
    disableConcurrentBuilds()
    timestamps()
  }

  environment {
    ENMASSE_ROOT = '/opt/enmasse'
  }

  stages {
    stage('Lint and security') {
      steps {
        sh '''
          set -eu
          gobin="$(go env GOBIN)"
          gopath="$(go env GOPATH)"
          if [ -n "$gobin" ]; then
            PATH="${gobin}:${PATH}"
          fi
          PATH="${gopath}/bin:${PATH}"
          export PATH

          # Full-tree lint still reports existing findings. Gate new code the
          # same way as .githooks/pre-commit.
          if [ -n "${CHANGE_TARGET:-}" ]; then
            git fetch --no-tags origin "${CHANGE_TARGET}"
            golangci-lint run --new-from-rev="origin/${CHANGE_TARGET}"
            NOANY_BASE="origin/${CHANGE_TARGET}" go run .githooks/noany.go
          elif git rev-parse --verify HEAD~1 >/dev/null 2>&1; then
            golangci-lint run --new-from-rev=HEAD~1
            NOANY_BASE=HEAD~1 go run .githooks/noany.go
          else
            golangci-lint run
            go run .githooks/noany.go
          fi
        '''
      }
    }

    stage('Master checks') {
      when {
        anyOf {
          branch 'master'
          changeRequest target: 'master'
        }
      }
      steps {
        sh '''
          set -eu
          gobin="$(go env GOBIN)"
          gopath="$(go env GOPATH)"
          if [ -n "$gobin" ]; then
            PATH="${gobin}:${PATH}"
          fi
          PATH="${gopath}/bin:${PATH}"
          export PATH

          go test ./...
          go build ./...
          govulncheck ./...
          docker build -t enmasse-be:ci .
        '''
      }
    }

    stage('Deploy STG') {
      when {
        allOf {
          not { changeRequest() }
          anyOf {
            branch 'release/hotfix'
            branch pattern: 'release/.*', comparator: 'REGEXP'
            branch pattern: 'hotfix/.*', comparator: 'REGEXP'
          }
        }
      }
      steps {
        sh '''
          set -eu
          chmod +x scripts/deploy.sh
          scripts/deploy.sh stg
        '''
      }
    }

    stage('Deploy prod') {
      when {
        allOf {
          not { changeRequest() }
          branch 'master'
        }
      }
      steps {
        sh '''
          set -eu
          chmod +x scripts/deploy.sh
          scripts/deploy.sh prod
        '''
      }
    }
  }
}
