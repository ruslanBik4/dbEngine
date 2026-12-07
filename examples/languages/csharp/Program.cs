// Uses the code generated into Data/ by: generate_db -driver sqlite -lang csharp
using Microsoft.Data.Sqlite;
using Shop.Data;

var file = args.Length > 0 ? args[0] : "../shop.db";
using var db = new SqliteConnection($"Data Source={file}");
db.Open();

var customers = new CustomersRepository(db);
var orders = new OrdersRepository(db);

// Upsert on the unique email: running the example again updates Ann.
await customers.UpsertAsync(new Customers { Name = "Ann", Email = "ann@example.com", Vip = true, CreatedAt = DateTime.UtcNow });
var ann = (await customers.SelectAsync("email = @email", new { email = "ann@example.com" })).Single();

var id = await orders.InsertAsync(new Orders { CustomerId = ann.Id, Total = 145.00, Note = "gift wrap" });
Console.WriteLine($"C#: new order {id} for customer {ann.Id}");

var order = await orders.FindAsync(id) ?? throw new Exception("order not found");
order.ShippedAt = DateTime.UtcNow;
await orders.UpdateAsync(order);

var big = await orders.SelectAsync("total > @min ORDER BY id DESC", new { min = 100 });
Console.WriteLine($"C#: {big.Count()} orders over 100, last shipped: {big.First().ShippedAt != null}");
