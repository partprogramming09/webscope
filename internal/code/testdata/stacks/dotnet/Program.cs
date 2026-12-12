var builder = WebApplication.CreateBuilder(args);
var app = builder.Build();

var api = app.MapGroup("/api/v2");
api.MapGet("/items/{id:int}", GetItem);
api.MapPost("/items", CreateItem);
app.MapDelete("/ping/{*slug}", () => Results.Ok());

app.Run();
