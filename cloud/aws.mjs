import { DynamoDBClient } from "@aws-sdk/client-dynamodb";
import { DynamoDBDocumentClient, GetCommand, UpdateCommand } from "@aws-sdk/lib-dynamodb";
const db = DynamoDBDocumentClient.from(new DynamoDBClient({}));
const TableName = process.env.TABLE_NAME || "Subscription";
const Key = {id:"ghe2"};
async function getItem(key) {
  return (await db.send(new GetCommand({TableName, Key:key, ConsistentRead:true}))).Item;
}
const storage = {
  async put(slot,value) {
    const remove = value === null;
    await db.send(new UpdateCommand({TableName, Key,
      UpdateExpression:remove ? "SET migrated = :v REMOVE #slot" : "SET #slot = :v",
      ExpressionAttributeNames:{"#slot":slot}, ExpressionAttributeValues:{":v":remove ? true : value}}));
  },
  get:()=>getItem(Key),
  async legacy(clash) {
    const item = await getItem({id:clash ? "latest_clash_subscription" : "latest_subscription"});
    return clash ? item?.config : item?.data;
  }
};
export async function handler(event) {
  const auth = Object.entries(event.headers || {}).find(([k])=>k.toLowerCase()==="authorization")?.[1];
  const r = await handle({method:event.requestContext?.http?.method || event.httpMethod, auth,
    query:event.queryStringParameters || {}, body:async()=>event.isBase64Encoded ?
      Buffer.from(event.body,"base64").toString("utf8") : event.body},process.env,storage);
  return {statusCode:r.status, headers:r.headers, body:r.body};
}
