using Microsoft.AspNetCore.Mvc;

namespace Demo.Controllers;

[ApiController]
[Route("api/[controller]")]
public class OrdersController : ControllerBase
{
    private readonly AppDbContext _db;

    public OrdersController(AppDbContext db) => _db = db;

    // [HttpGet("commented")]
    [HttpGet("{id:int}")]
    public IActionResult GetOne(int id)
    {
        var row = _db.Orders.Find(id);
        return Ok(row?.Total);
    }

    [HttpPost]
    public IActionResult Create([FromBody] OrderDto dto)
    {
        _db.Orders.Add(new Order { Total = dto.Total });
        return Ok();
    }

    [HttpPut("{id:int}")]
    public IActionResult Update(int id, [FromBody] OrderIn input)
    {
        var inv = _db.Invoices.Find(id);
        return Ok(inv);
    }

    [Route("/health")]
    public IActionResult Health() => Ok();
}
