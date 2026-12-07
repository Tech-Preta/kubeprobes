# Docker

Este documento descreve como usar o Docker para executar o kubeprobes.

A imagem final usa `gcr.io/distroless/static-debian12:nonroot`: binário estático,
sem shell, rodando como usuário não-root. O build acontece em `golang:1.26-alpine`.

## Construir a imagem Docker

Para construir a imagem Docker, execute o seguinte comando na raiz do projeto:

```sh
docker build -t kubeprobes:latest .
```

# Como executar o kubeprobes via Docker

## Comandos Básicos

### Exibir ajuda geral
```sh
docker run --rm kubeprobes:latest --help
```

### Exibir informações de versão
```sh
docker run --rm kubeprobes:latest version
```

### Exibir ajuda do comando scan
```sh
docker run --rm kubeprobes:latest scan --help
```

## Comando Scan - Análise de Probes

> **Atenção:** Se estiver usando um cluster local (ex: kind, minikube), adicione a flag `--network=host` para o container conseguir acessar o cluster.

### Scan básico

Monte seu kubeconfig local como volume e execute o scan:

```sh
docker run --rm --network=host \
  -v $HOME/.kube/config:/kubeconfig:ro \
  kubeprobes:latest scan --kubeconfig /kubeconfig
```

### Usando variável de ambiente KUBECONFIG

```sh
docker run --rm --network=host \
  -v $HOME/.kube/config:/kubeconfig:ro \
  -e KUBECONFIG=/kubeconfig \
  kubeprobes:latest scan
```

### Analisar um namespace específico

```sh
docker run --rm --network=host \
  -v $HOME/.kube/config:/kubeconfig:ro \
  kubeprobes:latest scan --kubeconfig /kubeconfig --namespace NOME_DO_NAMESPACE
```

### Analisar todos os namespaces

Use `--all-namespaces` (o antigo `--namespace ""` foi substituído):

```sh
docker run --rm --network=host \
  -v $HOME/.kube/config:/kubeconfig:ro \
  kubeprobes:latest scan --kubeconfig /kubeconfig --all-namespaces
```

### Scan com recomendações

```sh
docker run --rm --network=host \
  -v $HOME/.kube/config:/kubeconfig:ro \
  kubeprobes:latest scan --kubeconfig /kubeconfig --recommendation
```

### Scan de um tipo específico de probe

```sh
docker run --rm --network=host \
  -v $HOME/.kube/config:/kubeconfig:ro \
  kubeprobes:latest scan --kubeconfig /kubeconfig --probe-type liveness
```

### Saída JSON para CI

```sh
docker run --rm --network=host \
  -v $HOME/.kube/config:/kubeconfig:ro \
  kubeprobes:latest scan --kubeconfig /kubeconfig --all-namespaces --output json
```

O exit code é `1` quando há achados, então o container pode ser usado direto
como gate de pipeline.

## Dentro do cluster

A imagem não precisa de kubeconfig quando roda num Pod: ela usa a conta de
serviço (in-cluster config). Basta um ServiceAccount com `list` em pods.

## Comando Version

```sh
docker run --rm kubeprobes:latest version
docker run --rm kubeprobes:latest version --output=short
docker run --rm kubeprobes:latest version --output=json
```

### Exemplos de saída

```
⚠️  [MISSING LIVENESS PROBE] Pod default/vote-595d458c7c-fmj9g (container: vote)
⚠️  [MISSING READINESS PROBE] Pod default/vote-595d458c7c-fmj9g (container: vote)
⚠️  [INVALID STARTUP PROBE] Pod default/api-7d9c (container: api)
   ❌ successThreshold must be 1 for a startup probe, got 2
```

Se não houver pods no namespace:

```
No pods found in namespace NOME_DO_NAMESPACE
```

## Comando Completion

```sh
docker run --rm kubeprobes:latest completion bash
docker run --rm kubeprobes:latest completion zsh
docker run --rm kubeprobes:latest completion fish
docker run --rm kubeprobes:latest completion powershell
```

## Dicas Avançadas

```sh
docker run --rm --network=host \
  -v $HOME/.kube/config:/kubeconfig:ro \
  kubeprobes:latest scan \
    --kubeconfig /kubeconfig \
    --namespace production \
    --probe-type liveness \
    --recommendation
```

Para ver todas as opções disponíveis de qualquer subcomando:

```sh
docker run --rm kubeprobes:latest <subcomando> --help
```
