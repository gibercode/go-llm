# gemini-llm

API en Go (Gin) que se conecta a Gemini con el SDK oficial `google.golang.org/genai`.

```bash
export GEMINI_API_KEY=tu_clave   # https://aistudio.google.com/apikey
go run ./cmd/api

curl -s localhost:8080/api/v1/chat -H 'Content-Type: application/json' \
  -d '{"prompt":"Hola, ¿quién eres?"}'

curl -N localhost:8080/api/v1/chat/stream -H 'Content-Type: application/json' \
  -d '{"prompt":"Cuéntame un cuento corto"}'
```

La respuesta del modelo (`data.result`) siempre es JSON válido. Elige la forma con `format`
(`auto` por defecto: el modelo estructura el JSON según tu prompt; o `text`, `list`, `options`) o envía tu propio `schema` (JSON Schema):

```bash
curl -s localhost:8080/api/v1/chat -H 'Content-Type: application/json' \
  -d '{"prompt":"3 frutas tropicales","format":"list"}'
# {"success":true,"data":{"format":"list","result":{"items":["Mango","Papaya","Piña"]},...}}
```

Asistentes con contexto de dominio (`assistant` + `context`):

```bash
curl -s localhost:8080/api/v1/chat -H 'Content-Type: application/json' -d '{
  "assistant":"bodega",
  "prompt":"Doña Marta se llevó 2 harinas y un queso y quedó debiendo",
  "context":{"tasa_bcv":45.5,"precios_usd":{"harina":1.2,"queso":4}}}'
```

Estructura y buenas prácticas: `.claude/skills/gemini-api/SKILL.md`.

## Despliegue con GitHub Actions, ECR y EC2

El workflow `.github/workflows/deploy.yml` se ejecuta al subir cambios a `main`
o manualmente desde Actions sobre esa rama. Ejecuta los tests, construye la imagen
`linux/amd64`, la publica en ECR con el SHA del commit y despliega su digest exacto
en EC2 mediante SSM. La instancia descarga la imagen; no compila el proyecto.
Este workflow requiere una instancia x86_64 (por ejemplo, t3); para Graviton hay
que cambiar la plataforma de construcción a `linux/arm64`.

### Variables del repositorio GitHub

En Settings → Secrets and variables → Actions → Variables:

| Variable | Valor |
| --- | --- |
| `AWS_REGION` | Región de ECR y EC2 |
| `AWS_ROLE_ARN` | `arn:aws:iam::987435648983:role/github-deploy-go-llm` |
| `ECR_REPOSITORY` | Nombre del repositorio ECR, sin dominio ni etiqueta |
| `EC2_INSTANCE_ID` | ID de la instancia, por ejemplo `i-0123456789abcdef0` |

La autenticación usa OIDC: no se necesitan access keys en GitHub. La confianza
del rol debe autorizar este repositorio y la rama `main`. El workflow no utiliza
un GitHub Environment; si la confianza actual exige uno, hay que alinear ambos.

Además de los permisos de publicación en ECR, agrega al rol de GitHub esta
política, sustituyendo `REGION` e `INSTANCE_ID` por los valores reales:

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": "ssm:SendCommand",
      "Resource": [
        "arn:aws:ssm:REGION::document/AWS-RunShellScript",
        "arn:aws:ec2:REGION:987435648983:instance/INSTANCE_ID"
      ]
    },
    {
      "Effect": "Allow",
      "Action": "ssm:GetCommandInvocation",
      "Resource": "*"
    }
  ]
}
```

EC2 mantiene el rol `deploy_ecr_and_ec2`, con
`AmazonEC2ContainerRegistryReadOnly` y `AmazonSSMManagedInstanceCore`.
Debe aparecer online en Systems Manager y tener conectividad con SSM y ECR.

### Preparar EC2 una sola vez

En Ubuntu, instala Docker, Compose y AWS CLI. Si ya están instalados, verifica:

```bash
docker version
docker compose version
aws --version
aws sts get-caller-identity
```

El usuario `ubuntu` debe pertenecer al grupo `docker`. Desde Session Manager:

```bash
sudo usermod -aG docker ubuntu
sudo -iu ubuntu
mkdir -p /home/ubuntu/gemini-llm
chmod 700 /home/ubuntu/gemini-llm
cd /home/ubuntu/gemini-llm
umask 077
nano .env
```

Copia el contenido de `.env.ec2.example` y completa `GEMINI_API_KEY`. Usa un
modelo habilitado para tu clave. No agregues `API_IMAGE`: lo suministra el
pipeline. Protege el archivo:

```bash
chmod 600 /home/ubuntu/gemini-llm/.env
```

La clave permanece en EC2; no se incluye en la imagen ni en los comandos de SSM.
No hace falta clonar el repositorio en la instancia ni instalar Go, Git o Python:
el pipeline envía `compose.yaml` y los comandos de despliegue mediante SSM.
Toda la lógica está dentro de `.github/workflows/deploy.yml`, en Bash.
SSM prepara la carpeta y ejecuta Docker como `ubuntu`, sin `sudo` en los comandos
Docker. La instancia solo necesita Docker, Compose, AWS CLI y el agente SSM.

### Publicar y comprobar

Una vez configurados los requisitos, sube los cambios a `main` o ejecuta el
workflow desde GitHub Actions. Compose publica el puerto 80 del servidor hacia
el 8080 del contenedor, reinicia el servicio al arrancar Docker y limita los logs.
El pipeline espera a que `/health` responda correctamente; si falla, el job falla.

```bash
curl http://IP_PUBLICA/health
```

No se requiere abrir el puerto 22. El grupo de seguridad debe permitir HTTP en
el puerto 80. La API actual no tiene autenticación: para pruebas, limita la regla
de entrada a tu IP para evitar que terceros consuman tu cuota de Gemini.

Para inspeccionar el contenedor desde EC2, usa la imagen del despliegue
(URI con `@sha256:...`, visible en ECR):

```bash
cd /home/ubuntu/gemini-llm
export API_IMAGE='URI_ECR@sha256:DIGEST'
docker compose --project-name gemini-llm ps
docker compose --project-name gemini-llm logs --tail=100 api
```

La actualización recrea un único contenedor y puede producir una interrupción
breve. No hay rollback automático; un fallo de salud requiere revisar el job y
volver a desplegar una versión conocida. El healthcheck confirma que el proceso
responde, no valida la clave ni realiza solicitudes facturables a Gemini.

