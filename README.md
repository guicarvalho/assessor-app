# Assessor

Aplicação local para consolidar posições de investimentos.

## Execução local

Instale Docker e Docker Compose e execute `docker compose up --build`. Acesse <http://127.0.0.1:8080>. O serviço MCP estará disponível em `/mcp`. O banco não publica porta no host; a aplicação é publicada apenas em loopback.

Se a porta 8080 estiver ocupada, use `APP_PORT=18080 docker compose up --build` e acesse <http://127.0.0.1:18080>.

## Deploy na VPS

O workflow em `.github/workflows/deploy.yml` valida a branch `main` e, após os checks, chama `deploy-app assessor` no host configurado no Environment `production`. Cadastre nele `VPS_DEPLOY_KEY` (chave privada CI) e as variáveis `VPS_HOST` e `VPS_KNOWN_HOSTS` (linhas verificadas da chave SSH do host). A chave pública correspondente precisa ser adicionada a `ci_deploy_keys` no `infra-vps` e instalada com `make apply`; a chave de CI é diferente da deploy key de leitura que a VPS usa para clonar este repositório.

O deploy usa `compose.prod.yaml`: o serviço entra nas redes externas `vps_web` e `vps_private`, com alias `assessor-web`, sem publicar portas e sem criar banco local. Configure `DATABASE_URL`, as variáveis de bootstrap e as variáveis `S3_*` no `.env` da VPS. Antes do primeiro deploy, crie os recursos isolados do app e aplique, nessa ordem, `migrations/001_portfolio.sql` até `migrations/006_manager_letter_pdfs_object_storage.sql` no banco vazio; as migrações não são executadas automaticamente em bancos existentes. O domínio e sua rota Caddy são configurados no repositório `infra-vps` após o domínio ser definido.

Os dados ficam nos volumes Docker `postgres_data` e `storage_data`. Para parar, execute `docker compose down`; não inclua `-v` se quiser preservar os dados. Os scripts em `migrations/` são executados automaticamente apenas na criação inicial do volume PostgreSQL; em bancos existentes, aplique manualmente as migrações pendentes antes de subir a nova versão:

```sh
docker compose exec -T db psql -U assessor -d assessor < migrations/002_users_auth.sql
docker compose exec -T db psql -U assessor -d assessor < migrations/003_recommendations.sql
docker compose exec -T db psql -U assessor -d assessor < migrations/004_movements.sql
docker compose exec -T db psql -U assessor -d assessor < migrations/005_manager_letters.sql
docker compose exec -T db psql -U assessor -d assessor < migrations/006_manager_letter_pdfs_object_storage.sql
```

### Armazenamento de PDFs das cartas mensais (Object Storage / Cloudflare R2)

Os PDFs das cartas mensais são armazenados em object storage S3-compatível (o PostgreSQL mantém apenas os metadados e a chave `object_key` após a migration `migrations/006_manager_letter_pdfs_object_storage.sql`). No Docker Compose local, os serviços `storage` (`rustfs/rustfs`, fallback explícito após restrição das imagens MinIO nos registries) e `storage-init` (`amazon/aws-cli`) sobem o serviço S3-compatível em `127.0.0.1:9000` com o bucket privado já criado automaticamente antes da inicialização do `app`.

A aplicação exige as variáveis abaixo na inicialização (falhando explicitamente se ausentes ou inválidas, sem fallback para o banco):

- `S3_ENDPOINT` (obrigatória): URL do endpoint S3 usada pelo backend (`https://<account_id>.r2.cloudflarestorage.com` em produção com Cloudflare R2; `http://storage:9000` no Compose).
- `S3_BUCKET` (obrigatória): nome do bucket privado (ex.: `assessor-letters`).
- `S3_ACCESS_KEY_ID` (obrigatória): Access Key ID do bucket.
- `S3_SECRET_ACCESS_KEY` (obrigatória): Secret Access Key do bucket.
- `S3_REGION` (opcional, padrão `auto`): região S3 (`auto` para Cloudflare R2).
- `S3_PUBLIC_ENDPOINT` (opcional, padrão igual a `S3_ENDPOINT`): URL usada na assinatura dos links temporários enviados ao navegador (`http://127.0.0.1:9000` no Compose; omitir em produção R2).
- `S3_USE_PATH_STYLE` (opcional, padrão `true`): endereçamento path-style (`<endpoint>/<bucket>/<key>`).

### Primeiro acesso (bootstrap do proprietário)

A plataforma web exige autenticação por e-mail e senha (com perfis `owner` e `manager`). Configure no `.env` (baseado em `.env.example`) as variáveis de bootstrap do primeiro proprietário antes de iniciar o servidor com a tabela `users` vazia:

- `BOOTSTRAP_OWNER_EMAIL`: e-mail do primeiro proprietário (obrigatório quando `users` está vazia).
- `BOOTSTRAP_OWNER_PASSWORD`: senha inicial do primeiro proprietário (obrigatória quando `users` está vazia).
- `BOOTSTRAP_OWNER_NAME`: nome exibido (opcional; padrão `Proprietário`).

Se a tabela `users` já possuir registros, essas variáveis são ignoradas. Se estiver vazia e e-mail/senha não estiverem definidos, o servidor encerra com erro explícito.

Após entrar em `/login` como proprietário, gerencie novos usuários em `/users`. O endpoint `/mcp` permanece somente leitura e sem autenticação nesta versão.

## Importação da carteira

Baixe o modelo em <http://127.0.0.1:8080/carteira.csv> ou pelo link da interface. Preencha uma linha por posição, em CSV UTF-8, separado por ponto e vírgula; use datas `AAAA-MM-DD` e decimais com vírgula. Informe `data_base`, `instituicao`, `conta`, `ativo_id`, `ativo`, `classe`, `moeda` e `valor_mercado`; `emissor`, `pais`, `quantidade` e `preco_medio` são opcionais. As classes são `ações`, `FIIs`, `ETFs`, `CDBs`, `títulos públicos`, `fundos` e `outros`.

Na interface, selecione o arquivo e revise as linhas, os totais, as taxas e os avisos antes de confirmar. Cancelar descarta a prévia; confirmar uma data já existente substitui a carteira daquela data. Uma nova data deve conter todas as posições que se deseja manter nela.

Exemplo de preenchimento (os nomes e valores são fictícios; mantenha o cabeçalho do modelo):

```csv
data_base;instituicao;conta;ativo_id;ativo;classe;moeda;valor_mercado;emissor;pais;quantidade;preco_medio
2026-12-17;BTG;Investimentos;PETR4;Petrobras PN;ações;BRL;1250,50;Petrobras;BR;50;25,01
2026-12-17;XP;Renda Variável;HGLG11;CSHG Logística;FIIs;BRL;980,00;CSHG;BR;8;122,50
2026-12-17;Conta internacional;Brokerage;AAPL;Apple Inc.;ações;USD;500,00;Apple Inc.;US;2;250,00
```

Cada linha representa uma posição em uma conta. Use o mesmo `data_base` para todas as posições do arquivo; `ativo_id` deve identificar o instrumento de forma estável. Para campos opcionais desconhecidos, deixe a célula vazia, sem remover os separadores. Atualize a data e substitua os exemplos pelos valores da sua carteira antes de importar.

## MCP local

Configure seu cliente MCP para o transporte Streamable HTTP no endereço `http://127.0.0.1:8080/mcp` (ajuste a porta se usou `APP_PORT`). As ferramentas disponíveis são `portfolio_summary`, `portfolio_positions` e `portfolio_asset`; elas consultam dados e não alteram a carteira. O acesso é local e não possui autenticação para exposição pela internet.

## Verificações

Execute `go test ./...`, `go vet ./...` e `docker compose config`. Sem `TEST_DATABASE_URL`, os testes de integração com PostgreSQL são ignorados.

Para executá-los, use exclusivamente um banco descartável vazio chamado `assessor_test`. Com o serviço `db` do Compose ativo, os comandos abaixo criam esse banco, aplicam o esquema e rodam os testes dentro da rede Docker; a criação falha se o banco já existir, sem substituí-lo. O nome de rede abaixo pressupõe o projeto Compose padrão `assessor`:

```sh
docker compose exec -T db createdb -U assessor assessor_test
docker compose exec -T db psql -U assessor -d assessor_test < migrations/001_portfolio.sql
docker compose exec -T db psql -U assessor -d assessor_test < migrations/002_users_auth.sql
docker compose exec -T db psql -U assessor -d assessor_test < migrations/003_recommendations.sql
docker compose exec -T db psql -U assessor -d assessor_test < migrations/004_movements.sql
docker compose exec -T db psql -U assessor -d assessor_test < migrations/005_manager_letters.sql
docker compose exec -T db psql -U assessor -d assessor_test < migrations/006_manager_letter_pdfs_object_storage.sql
docker run --rm --network assessor_default -v "$PWD:/src" -w /src \
  -e TEST_DATABASE_URL='postgres://assessor:assessor@db:5432/assessor_test?sslmode=disable' \
  golang:1.27 go test ./... -count=1
```

Após conferir que `assessor_test` foi criado exclusivamente para esta execução e não contém dados necessários, remova-o com `docker compose exec -T db dropdb -U assessor assessor_test`.
