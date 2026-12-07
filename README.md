# Kubeprobes

[![OpenSSF Best Practices](https://www.bestpractices.dev/projects/10573/badge)](https://www.bestpractices.dev/projects/10573)

Uma ferramenta CLI para verificar probes do Kubernetes em seus workloads.

## Funcionalidades

- Verifica liveness, readiness e startup probes
- Aponta probes configuradas de forma que quebra na prática (sem handler,
  `successThreshold > 1`, `timeoutSeconds >= periodSeconds`, delay longo em liveness)
- Varre um namespace ou o cluster inteiro (`--all-namespaces`)
- Ignora por padrão pods já finalizados e pods de Job/CronJob, onde a ausência de
  probe é esperada
- Saída em texto ou JSON (`--output json`), com exit code 1 para usar em CI
- Fornece recomendações de configuração
- Roda com kubeconfig, `$KUBECONFIG` ou direto dentro de um Pod (in-cluster)

## Requisitos

- **Go**: 1.26 ou superior (o `go.mod` usa `go 1.26.0` / `toolchain go1.26.11`)
- **Kubernetes**: 1.28+ (cliente `k8s.io/client-go v0.31.0`)
- **Sistema**: Linux, macOS, ou Windows

Para atualizar o cliente do Kubernetes, veja [Atualização de dependências](#atualização-de-dependências).

## Instalação

> Para uso com Docker, consulte a [documentação Docker](docs/docker.md).

### Binários Pré-compilados

Baixe o binário apropriado para seu sistema da [página de releases](https://github.com/Tech-Preta/kubeprobes/releases).

### Compilando do Código Fonte

1. Clone o repositório:

```bash
git clone https://github.com/Tech-Preta/kubeprobes.git
```

2. Entre no diretório do projeto:

```bash
cd kubeprobes
```

3. Compile o código fonte:

```bash
make build
```

4. (Opcional) Instale o binário no sistema:

```bash
make install
```

5. Verifique se a instalação foi bem sucedida:

```bash
kubeprobes --help
```

## Uso

O kubeprobes oferece subcomandos e segue as **convenções de linha de comando POSIX**
(flags curtas e longas, agrupamento, ordem flexível e `--flag=valor`).

### Comando Scan

```bash
# Verificar todos os tipos de probes no namespace padrão
kubeprobes scan

# Verificar um tipo específico de probe com recomendações
kubeprobes scan --probe-type liveness --recommendation

# Sintaxe POSIX: flags curtas agrupadas
kubeprobes scan -rp liveness

# Verificar em um namespace específico
kubeprobes scan --namespace meu-namespace

# Cluster inteiro, com JSON para CI
kubeprobes scan --all-namespaces --output json

# Usar um kubeconfig e contexto específicos
kubeprobes scan --kubeconfig /path/to/kubeconfig --kubeContext meu-contexto

# Limitar o tempo total da varredura
kubeprobes scan --timeout 2m
```

#### Flags do scan

- `-k, --kubeconfig`: Caminho do kubeconfig (padrão: `$KUBECONFIG` ou `~/.kube/config`)
- `-c, --kubeContext`: Contexto do Kubernetes (padrão: contexto atual)
- `-n, --namespace`: Namespace a varrer (padrão: `default`)
- `-p, --probe-type`: `liveness`, `readiness` ou `startup` (padrão: todos)
- `-r, --recommendation`: Mostra recomendações para o que foi encontrado
- `-A, --all-namespaces`: Varre todos os namespaces de uma vez
- `--include-jobs`: Inclui pods de Job/CronJob (ignorados por padrão)
- `-o, --output`: `text` ou `json` (padrão: `text`)
- `-t, --timeout`: Tempo limite total da varredura; `0` desliga (padrão: `0`)

Init containers não são varridos em nenhum modo: o Kubernetes não suporta
liveness, readiness ou startup probe neles, então não há o que validar.

### Códigos de saída

- `0`: nenhum problema encontrado
- `1`: problemas encontrados, ou a varredura falhou

### Saída JSON

```bash
kubeprobes scan --output json
```

```json
{
  "namespace": "default",
  "scannedContainers": 12,
  "skippedPods": 2,
  "findings": [
    {
      "namespace": "default",
      "pod": "api-7d9c",
      "container": "api",
      "probe": "readiness",
      "status": "missing",
      "message": "no readiness probe configured"
    }
  ]
}
```

### Comando Version

```bash
kubeprobes version
kubeprobes version --output=short
kubeprobes version --output=json
```

### Comando Completion

```bash
kubeprobes completion bash
kubeprobes completion zsh
kubeprobes completion fish
kubeprobes completion powershell
```

## Execução dentro do cluster

Sem `--kubeconfig` nem `--kubeContext`, o kubeprobes tenta primeiro a conta de
serviço do próprio Pod. Isso permite rodar como Job/CronJob de auditoria sem
montar kubeconfig:

```yaml
apiVersion: batch/v1
kind: Job
metadata:
  name: kubeprobes
spec:
  template:
    spec:
      serviceAccountName: kubeprobes
      restartPolicy: Never
      containers:
        - name: kubeprobes
          image: ghcr.io/tech-preta/kubeprobes:latest
          args: ["scan", "--all-namespaces", "--output", "json"]
```

O ServiceAccount precisa de `list` em `pods` (`ClusterRole` + `ClusterRoleBinding`).

## Desenvolvimento

### Executando Testes

```bash
make test

# Com cobertura
go test -coverprofile=coverage.out ./...
go tool cover -html=coverage.out

# Um pacote específico
go test -v ./internal/scanner/
```

O CI (`.github/workflows/ci.yml`) roda `go vet`, `go test -race` e exige 75% de
cobertura, além de lint (`golangci-lint`) e build cruzado para Linux, macOS e
Windows (amd64/arm64).

### Atualização de dependências

O `go.mod` está em `k8s.io/client-go v0.31.0` (Kubernetes 1.31). A linha atual é a
`v0.37.x` (Kubernetes 1.37), que exige **Go 1.26** — compatível com o `go.mod`.

Como o `go.sum` precisa ser regenerado junto, a atualização tem que ser feita
numa máquina com shell e Go 1.26 instalado:

```bash
go get k8s.io/api@v0.37.3 k8s.io/apimachinery@v0.37.3 k8s.io/client-go@v0.37.3
go get github.com/spf13/cobra@v1.10.2
go mod tidy
go build ./... && go test ./...
```

Depois comite `go.mod` e `go.sum` juntos. O CI valida o resultado com
`go mod verify`, `go vet` e `go test`.

## Segurança

Este projeto segue as melhores práticas de segurança do OpenSSF. Para reportar uma vulnerabilidade, por favor consulte nosso [SECURITY.md](SECURITY.md).

## Releases

Este projeto utiliza um processo automatizado de releases através do GitHub Actions e GoReleaser.

- **Criação de Release**: uma tag `v*` (ex: `v1.0.0`) dispara o workflow.
- **Artefatos**: binários para Linux, macOS e Windows (amd64/arm64) e imagens no GHCR.
- **Versão do Go**: lida do `go.mod` (`go-version-file`), sem número fixo no workflow.

```bash
git tag v1.0.0
git push origin v1.0.0
```

## Contribuindo

Contribuições são bem-vindas! Por favor, leia nosso [CONTRIBUTING.md](CONTRIBUTING.md) para detalhes sobre nosso código de conduta e o processo para enviar pull requests.

## Licença

Este projeto está licenciado sob a licença MIT - veja o arquivo [LICENSE](LICENSE) para detalhes.

## Changelog

Veja [CHANGELOG.md](CHANGELOG.md) para uma lista de mudanças.
