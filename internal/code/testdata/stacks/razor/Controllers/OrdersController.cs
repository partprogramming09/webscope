using Microsoft.AspNetCore.Mvc;
using System.ComponentModel.DataAnnotations;

namespace Demo.Controllers;

[ApiController]
public class OrdersController : ControllerBase
{
    [HttpPost("/orders")]
    public IActionResult Create([FromBody] OrderInput input)
    {
        return Ok();
    }
}

public class OrderInput
{
    [Required]
    public int ClientId { get; set; }
    [Required]
    public decimal Total { get; set; }
}
